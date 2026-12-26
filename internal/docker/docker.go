package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"nook/internal/config"
)

var (
	ErrInvalidInput = errors.New("invalid docker action request")
	ErrForbidden    = errors.New("forbidden docker action")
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
	IsSelf     bool    `json:"is_self,omitempty"`
}

type Snapshot struct {
	Available  bool        `json:"available"`
	Running    int         `json:"running"`
	Total      int         `json:"total"`
	Containers []Container `json:"containers"`
	StatsFresh bool        `json:"stats_fresh,omitempty"`
	Error      string      `json:"error,omitempty"`
	UpdatedAt  string      `json:"updated_at"`
}

type cpuSample struct {
	total  uint64
	system uint64
}

type Poller struct {
	cfgGetter        func() config.DockerConfig
	staticDisabled   bool
	defaultTransport *http.Transport
	client           *http.Client
	sockMu           sync.Mutex
	lastSocketPath   string
	collectMu        sync.Mutex
	mu               sync.RWMutex
	snapshot         Snapshot
	lastActive       atomic.Int64
	lastStatsActive  atomic.Int64
	lastCollectAt    atomic.Int64
	triggerStatsCh   chan struct{}
	prevMu           sync.Mutex
	prevCPU          map[string]cpuSample
}

func (p *Poller) currentConfig() (enabled bool, socketPath string, interval time.Duration) {
	var cfg config.DockerConfig
	if p.cfgGetter != nil {
		cfg = p.cfgGetter()
	}
	socketPath = cfg.Socket
	if socketPath == "" {
		socketPath = "/var/run/docker.sock"
	}
	interval = time.Duration(cfg.PollIntervalSeconds) * time.Second
	if interval <= 0 {
		interval = 5 * time.Second
	}
	return cfg.Enabled, socketPath, interval
}

func (p *Poller) currentSocketPath() string {
	_, sock, _ := p.currentConfig()
	return sock
}

func NewDynamicPoller(cfgGetter func() config.DockerConfig) *Poller {
	p := &Poller{
		cfgGetter:      cfgGetter,
		snapshot:       Snapshot{Containers: []Container{}},
		triggerStatsCh: make(chan struct{}, 1),
		prevCPU:        map[string]cpuSample{},
	}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", p.currentSocketPath())
		},
	}
	p.defaultTransport = tr
	p.client = &http.Client{
		Transport: tr,
		Timeout:   3 * time.Second,
	}
	p.lastActive.Store(time.Now().Unix())
	return p
}

func NewPoller(enabled bool, socketPath string, interval time.Duration) *Poller {
	if socketPath == "" {
		socketPath = "/var/run/docker.sock"
	}
	if interval <= 0 {
		interval = 5 * time.Second
	}
	secs := int(interval / time.Second)
	if secs <= 0 {
		secs = 5
	}
	p := NewDynamicPoller(func() config.DockerConfig {
		return config.DockerConfig{
			Enabled:             enabled,
			Socket:              socketPath,
			PollIntervalSeconds: secs,
		}
	})
	p.staticDisabled = !enabled
	return p
}

// Touch records recent client activity so background polling stays active.
func (p *Poller) Touch() {
	p.lastActive.Store(time.Now().Unix())
}

// TouchStats records recent Docker drawer activity so per-container CPU/RAM
// stats are fetched on demand instead of continuously when the drawer is closed.
func (p *Poller) TouchStats() {
	now := time.Now().Unix()
	prev := p.lastStatsActive.Swap(now)
	p.lastActive.Store(now)
	if now-prev > 15 {
		select {
		case p.triggerStatsCh <- struct{}{}:
		default:
		}
	}
}

func (p *Poller) Start(ctx context.Context) {
	if p.staticDisabled {
		return
	}
	go func() {
		p.collect(ctx, false)
		for {
			_, _, interval := p.currentConfig()
			timer := time.NewTimer(interval)
			select {
			case <-p.triggerStatsCh:
				timer.Stop()
				p.collect(ctx, true)
			case <-timer.C:
				now := time.Now().Unix()
				idle := now-p.lastActive.Load() > 30
				if idle && now-p.lastCollectAt.Load() < 60 {
					continue
				}
				withStats := now-p.lastStatsActive.Load() <= 15
				p.collect(ctx, withStats)
			case <-ctx.Done():
				timer.Stop()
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

func isSelfContainer(c Container) bool {
	if hn, err := os.Hostname(); err == nil && len(hn) >= 12 {
		if strings.HasPrefix(c.ID, hn) || strings.HasPrefix(hn, c.ID) {
			return true
		}
	}
	if _, err := os.Stat("/.dockerenv"); err == nil && strings.EqualFold(c.Name, "nook") {
		return true
	}
	return false
}

// Action runs a lifecycle action ("stop" or "restart") on a container via
// the Docker socket API, then refreshes the container list quickly.
func (p *Poller) Action(ctx context.Context, id, action string) error {
	enabled, _, _ := p.currentConfig()
	if !enabled {
		return fmt.Errorf("%w: docker monitoring is disabled", ErrForbidden)
	}
	if action != "stop" && action != "restart" {
		return fmt.Errorf("%w: unsupported action %q", ErrInvalidInput, action)
	}

	// Strictly match against the known container snapshot (prevents name
	// aliases or short prefixes from bypassing self-protection).
	snap := p.Get()
	var target *Container
	for i := range snap.Containers {
		if snap.Containers[i].ID == id {
			c := snap.Containers[i]
			target = &c
			break
		}
	}
	if target == nil {
		return fmt.Errorf("%w: unknown container id", ErrInvalidInput)
	}
	if isSelfContainer(*target) {
		return fmt.Errorf("%w: refusing to %s the Nook container itself", ErrForbidden, action)
	}

	// Stop/restart can take up to the grace period; use a dedicated timeout.
	client := &http.Client{Transport: p.client.Transport, Timeout: 30 * time.Second}
	endpoint := "http://docker/containers/" + url.PathEscape(target.ID) + "/" + action + "?t=10"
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
	refreshCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	p.collect(refreshCtx, false)
	return nil
}

func (p *Poller) collect(ctx context.Context, withStats bool) {
	p.collectMu.Lock()
	defer p.collectMu.Unlock()
	p.lastCollectAt.Store(time.Now().Unix())

	enabled, socketPath, _ := p.currentConfig()
	if !enabled {
		p.setSnapshot(Snapshot{
			Available:  false,
			Containers: []Container{},
			UpdatedAt:  time.Now().Format("15:04:05"),
		})
		return
	}

	p.sockMu.Lock()
	if p.lastSocketPath != "" && p.lastSocketPath != socketPath && p.defaultTransport != nil {
		p.defaultTransport.CloseIdleConnections()
	}
	p.lastSocketPath = socketPath
	p.sockMu.Unlock()

	if _, err := os.Stat(socketPath); err != nil {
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

	prevSnap := p.Get()
	prevByID := make(map[string]Container, len(prevSnap.Containers))
	for _, c := range prevSnap.Containers {
		prevByID[c.ID] = c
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
		c := Container{
			ID:     shortID,
			Name:   name,
			Image:  r.Image,
			State:  r.State,
			Status: r.Status,
		}
		c.IsSelf = isSelfContainer(c)
		if r.State == "running" {
			running++
			if !withStats {
				if prev, ok := prevByID[shortID]; ok && prev.State == "running" {
					c.CPUPct = prev.CPUPct
					c.MemMB = prev.MemMB
					c.MemLimitMB = prev.MemLimitMB
				}
			}
		}
		containers[i] = c
	}

	// Prune removed container IDs from prevCPU so memory stays bounded.
	liveIDs := make(map[string]struct{}, len(raws))
	for _, r := range raws {
		liveIDs[r.ID] = struct{}{}
	}
	p.prevMu.Lock()
	for id := range p.prevCPU {
		if _, ok := liveIDs[id]; !ok {
			delete(p.prevCPU, id)
		}
	}
	p.prevMu.Unlock()

	if withStats {
		// Fetch live CPU/RAM stats using one-shot=true (no 1s dockerd stall).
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
	}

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
		StatsFresh: withStats,
		UpdatedAt:  time.Now().Format("15:04:05"),
	})
}

func (p *Poller) fetchStats(ctx context.Context, id string) (cpuPct, memMB, memLimitMB float64) {
	reqCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "http://docker/containers/"+id+"/stats?stream=false&one-shot=true", nil)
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

	curr := cpuSample{
		total:  st.CPUStats.CPUUsage.TotalUsage,
		system: st.CPUStats.SystemCPUUsage,
	}
	var prev cpuSample
	if st.PreCPUStats.CPUUsage.TotalUsage > 0 && st.PreCPUStats.SystemCPUUsage > 0 {
		prev = cpuSample{
			total:  st.PreCPUStats.CPUUsage.TotalUsage,
			system: st.PreCPUStats.SystemCPUUsage,
		}
	} else {
		p.prevMu.Lock()
		prev = p.prevCPU[id]
		p.prevCPU[id] = curr
		p.prevMu.Unlock()
	}

	if prev.total > 0 && prev.system > 0 && curr.total > prev.total && curr.system > prev.system {
		cpuDelta := float64(curr.total - prev.total)
		sysDelta := float64(curr.system - prev.system)
		numCPU := float64(st.CPUStats.OnlineCPUs)
		if numCPU == 0 {
			numCPU = float64(len(st.CPUStats.CPUUsage.PercpuUsage))
		}
		if numCPU == 0 {
			numCPU = 1
		}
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
