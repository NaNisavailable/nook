package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type Container struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Image      string  `json:"image"`
	State      string  `json:"state"`
	Status     string  `json:"status"`
	CPUPct     float64 `json:"cpu_pct"`
	MemMB      float64 `json:"mem_mb"`
	MemLimitMB float64 `json:"mem_limit_mb"`
}

type Snapshot struct {
	Available  bool        `json:"available"`
	Running    int         `json:"running"`
	Total      int         `json:"total"`
	Containers []Container `json:"containers"`
	Error      string      `json:"error,omitempty"`
	UpdatedAt  string      `json:"updated_at"`
}

type Poller struct {
	enabled    bool
	socketPath string
	interval   time.Duration
	client     *http.Client
	collectMu  sync.Mutex
	mu         sync.RWMutex
	snapshot   Snapshot
}

func NewPoller(enabled bool, socketPath string, interval time.Duration) *Poller {
	if socketPath == "" {
		socketPath = "/var/run/docker.sock"
	}
	if interval <= 0 {
		interval = 5 * time.Second
	}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socketPath)
		},
	}
	return &Poller{
		enabled:    enabled,
		socketPath: socketPath,
		interval:   interval,
		client: &http.Client{
			Transport: tr,
			Timeout:   2 * time.Second,
		},
		snapshot: Snapshot{Containers: []Container{}},
	}
}

func (p *Poller) Start(ctx context.Context) {
	if !p.enabled {
		return
	}
	go func() {
		p.collect(ctx)
		ticker := time.NewTicker(p.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				p.collect(ctx)
			case <-ctx.Done():
				return
			}
		}
	}()
}

type dockerContainerRaw struct {
	ID     string   `json:"Id"`
	Names  []string `json:"Names"`
	Image  string   `json:"Image"`
	State  string   `json:"State"`
	Status string   `json:"Status"`
}

type dockerStatsRaw struct {
	CPUStats struct {
		CPUUsage struct {
			TotalUsage  uint64   `json:"total_usage"`
			PercpuUsage []uint64 `json:"percpu_usage"`
		} `json:"cpu_usage"`
		SystemCPUUsage uint64 `json:"system_cpu_usage"`
		OnlineCPUs     uint64 `json:"online_cpus"`
	} `json:"cpu_stats"`
	PreCPUStats struct {
		CPUUsage struct {
			TotalUsage uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
		SystemCPUUsage uint64 `json:"system_cpu_usage"`
	} `json:"precpu_stats"`
	MemoryStats struct {
		Usage uint64 `json:"usage"`
		Limit uint64 `json:"limit"`
		Stats struct {
			InactiveFile uint64 `json:"inactive_file"`
		} `json:"stats"`
	} `json:"memory_stats"`
}

var containerIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

// Action runs a lifecycle action ("stop" or "restart") on a container via
// the Docker socket API, then refreshes the snapshot.
func (p *Poller) Action(ctx context.Context, id, action string) error {
	if !p.enabled {
		return fmt.Errorf("docker monitoring is disabled")
	}
	if action != "stop" && action != "restart" {
		return fmt.Errorf("unsupported action %q", action)
	}
	if !containerIDPattern.MatchString(id) {
		return fmt.Errorf("invalid container id")
	}
	// Refuse to stop/restart ourselves: in a container the hostname is
	// the short container ID by default.
	if hn, err := os.Hostname(); err == nil && len(hn) >= 12 && strings.HasPrefix(id, hn) {
		return fmt.Errorf("refusing to %s the Nook container itself", action)
	}
	// Stop/restart can take up to the grace period; the poll client's 2s
	// timeout is too short, so use a dedicated client for actions.
	client := &http.Client{Transport: p.client.Transport, Timeout: 30 * time.Second}
	endpoint := "http://docker/containers/" + url.PathEscape(id) + "/" + action + "?t=10"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	// 204 = done, 304 = already in the requested state.
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusNotModified {
		var apiErr struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(body, &apiErr) == nil && apiErr.Message != "" {
			return fmt.Errorf("docker api status %d: %s", resp.StatusCode, apiErr.Message)
		}
		return fmt.Errorf("docker api status %d", resp.StatusCode)
	}
	refreshCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	p.collect(refreshCtx)
	return nil
}

func (p *Poller) collect(ctx context.Context) {
	p.collectMu.Lock()
	defer p.collectMu.Unlock()
	if _, err := os.Stat(p.socketPath); err != nil {
		p.setSnapshot(Snapshot{
			Available:  false,
			Containers: []Container{},
			Error:      "Docker socket unavailable",
			UpdatedAt:  time.Now().Format("15:04:05"),
		})
		return
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker/containers/json?all=1", nil)
	if err != nil {
		return
	}
	resp, err := p.client.Do(req)
	if err != nil {
		p.setSnapshot(Snapshot{
			Available:  false,
			Containers: []Container{},
			Error:      err.Error(),
			UpdatedAt:  time.Now().Format("15:04:05"),
		})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		p.setSnapshot(Snapshot{
			Available:  false,
			Containers: []Container{},
			Error:      fmt.Sprintf("docker api status %d", resp.StatusCode),
			UpdatedAt:  time.Now().Format("15:04:05"),
		})
		return
	}

	var raws []dockerContainerRaw
	if err := json.NewDecoder(resp.Body).Decode(&raws); err != nil {
		p.setSnapshot(Snapshot{
			Available:  false,
			Containers: []Container{},
			Error:      err.Error(),
			UpdatedAt:  time.Now().Format("15:04:05"),
		})
		return
	}

	containers := make([]Container, len(raws))
	running := 0
	for i, r := range raws {
		name := r.ID[:min(12, len(r.ID))]
		if len(r.Names) > 0 {
			name = strings.TrimPrefix(r.Names[0], "/")
		}
		shortID := r.ID
		if len(shortID) > 12 {
			shortID = shortID[:12]
		}
		containers[i] = Container{
			ID:     shortID,
			Name:   name,
			Image:  r.Image,
			State:  r.State,
			Status: r.Status,
		}
		if r.State == "running" {
			running++
		}
	}

	// Fetch live CPU/RAM stats for running containers with bounded concurrency.
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i := range containers {
		if containers[i].State != "running" {
			continue
		}
		wg.Add(1)
		go func(idx int, id string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			cpuPct, memMB, memLimitMB := p.fetchStats(ctx, id)
			containers[idx].CPUPct = cpuPct
			containers[idx].MemMB = memMB
			containers[idx].MemLimitMB = memLimitMB
		}(i, raws[i].ID)
	}
	wg.Wait()

	sort.Slice(containers, func(i, j int) bool {
		if containers[i].State != containers[j].State {
			return containers[i].State == "running"
		}
		return strings.ToLower(containers[i].Name) < strings.ToLower(containers[j].Name)
	})

	p.setSnapshot(Snapshot{
		Available:  true,
		Running:    running,
		Total:      len(containers),
		Containers: containers,
		UpdatedAt:  time.Now().Format("15:04:05"),
	})
}

func (p *Poller) fetchStats(ctx context.Context, id string) (cpuPct, memMB, memLimitMB float64) {
	reqCtx, cancel := context.WithTimeout(ctx, 1800*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "http://docker/containers/"+id+"/stats?stream=false", nil)
	if err != nil {
		return 0, 0, 0
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return 0, 0, 0
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return 0, 0, 0
	}

	var st dockerStatsRaw
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		return 0, 0, 0
	}

	cpuDelta := float64(st.CPUStats.CPUUsage.TotalUsage - st.PreCPUStats.CPUUsage.TotalUsage)
	sysDelta := float64(st.CPUStats.SystemCPUUsage - st.PreCPUStats.SystemCPUUsage)
	numCPU := float64(st.CPUStats.OnlineCPUs)
	if numCPU == 0 {
		numCPU = float64(len(st.CPUStats.CPUUsage.PercpuUsage))
	}
	if numCPU == 0 {
		numCPU = 1
	}
	if cpuDelta > 0 && sysDelta > 0 {
		cpuPct = float64(int((cpuDelta/sysDelta)*numCPU*1000+0.5)) / 10
	}

	memUsage := st.MemoryStats.Usage
	if st.MemoryStats.Stats.InactiveFile > 0 && memUsage > st.MemoryStats.Stats.InactiveFile {
		memUsage -= st.MemoryStats.Stats.InactiveFile
	}
	memMB = float64(int(float64(memUsage)/(1024*1024)*10+0.5)) / 10
	memLimitMB = float64(int(float64(st.MemoryStats.Limit)/(1024*1024)*10+0.5)) / 10
	return cpuPct, memMB, memLimitMB
}

func (p *Poller) setSnapshot(s Snapshot) {
	p.mu.Lock()
	p.snapshot = s
	p.mu.Unlock()
}

func (p *Poller) Get() Snapshot {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.snapshot
}
