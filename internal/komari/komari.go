package komari

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"nook/internal/config"
)

type NodeEntry struct {
	Used    string `json:"used"`
	Rem     string `json:"rem"`
	Pct     string `json:"pct"`
	Summary string `json:"summary"`
	Online  *bool  `json:"online,omitempty"`
}

type NodeItem struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Used    string `json:"used"`
	Rem     string `json:"rem"`
	Pct     string `json:"pct"`
	Summary string `json:"summary"`
	Online  *bool  `json:"online,omitempty"`
}

type Snapshot struct {
	UpdatedAt string               `json:"updated_at"`
	Source    string               `json:"source"`
	Nodes     map[string]NodeEntry `json:"nodes"`
	Items     []NodeItem           `json:"items"`
}

type OverrideConfig struct {
	URL       string `json:"url"`
	APIKey    string `json:"api_key"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

type Status struct {
	Enabled   bool   `json:"enabled"`
	URL       string `json:"url"`
	HasAPIKey bool   `json:"has_api_key"`
	Source    string `json:"source"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

type Poller struct {
	cfgGetter func() config.KomariConfig
	configDir string
	envURL    string
	envAPIKey string
	mu        sync.RWMutex
	snapshot  Snapshot
	override  OverrideConfig
}

var nonAlnumRe = regexp.MustCompile(`[^a-z0-9]+`)

func NewPoller(configDir string, cfgGetter func() config.KomariConfig) *Poller {
	return &Poller{
		configDir: configDir,
		cfgGetter: cfgGetter,
		envURL:    strings.TrimRight(strings.TrimSpace(os.Getenv("KOMARI_URL")), "/"),
		envAPIKey: strings.TrimSpace(os.Getenv("KOMARI_API_KEY")),
		snapshot: Snapshot{
			Source: "empty",
			Nodes:  map[string]NodeEntry{},
			Items:  []NodeItem{},
		},
	}
}

func (p *Poller) overridePath() string {
	return filepath.Join(p.configDir, "data", "komari-secret.json")
}

func (p *Poller) LoadOverride() error {
	raw, err := os.ReadFile(p.overridePath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var ov OverrideConfig
	if err := json.Unmarshal(raw, &ov); err != nil {
		return err
	}
	p.mu.Lock()
	p.override = ov
	p.mu.Unlock()
	return nil
}

// EffectiveConfig resolves Komari settings with priority:
// settings UI override > KOMARI_URL/KOMARI_API_KEY env > config.yaml.
func (p *Poller) EffectiveConfig() config.KomariConfig {
	cfg := p.cfgGetter()
	p.mu.RLock()
	ov := p.override
	p.mu.RUnlock()

	if p.envURL != "" {
		cfg.URL = p.envURL
		cfg.Enabled = true
	}
	if p.envAPIKey != "" {
		cfg.APIKey = p.envAPIKey
		cfg.Enabled = true
	}
	if u := strings.TrimSpace(ov.URL); u != "" {
		cfg.URL = u
		cfg.Enabled = true
	}
	if k := strings.TrimSpace(ov.APIKey); k != "" {
		cfg.APIKey = k
		cfg.Enabled = true
	}
	return cfg
}

func (p *Poller) Status() Status {
	cfg := p.EffectiveConfig()
	p.mu.RLock()
	snap := p.snapshot
	ovUpdated := p.override.UpdatedAt
	p.mu.RUnlock()

	updatedAt := snap.UpdatedAt
	if updatedAt == "" {
		updatedAt = ovUpdated
	}
	return Status{
		Enabled:   cfg.Enabled,
		URL:       cfg.URL,
		HasAPIKey: strings.TrimSpace(cfg.APIKey) != "",
		Source:    snap.Source,
		UpdatedAt: updatedAt,
	}
}

func (p *Poller) UpdateOverride(_ context.Context, rawURL, rawAPIKey string) error {
	url := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	if url != "" && !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return fmt.Errorf("Komari URL must start with http:// or https://")
	}
	apiKey := strings.TrimSpace(rawAPIKey)

	p.mu.RLock()
	next := p.override
	p.mu.RUnlock()

	next.URL = url
	if apiKey != "" {
		next.APIKey = apiKey
	}
	next.UpdatedAt = time.Now().Format("2006-01-02 15:04:05")

	path := p.overridePath()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		return fmt.Errorf("write override: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("commit override: %w", err)
	}

	p.mu.Lock()
	p.override = next
	p.mu.Unlock()

	go func() {
		pollCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		p.poll(pollCtx)
	}()
	return nil
}

func (p *Poller) Start(ctx context.Context) {
	if err := p.LoadOverride(); err != nil {
		log.Printf("komari override load failed: %v", err)
	}
	// Load fallback immediately for instant first response (< 1ms).
	if snap, err := p.loadFallback(); err == nil {
		p.set(snap)
	}

	go func() {
		p.poll(ctx)
		for {
			interval := time.Duration(p.EffectiveConfig().PollIntervalSeconds) * time.Second
			if interval <= 0 {
				interval = 5 * time.Minute
			}
			select {
			case <-time.After(interval):
				p.poll(ctx)
			case <-ctx.Done():
				return
			}
		}
	}()
}

func (p *Poller) poll(ctx context.Context) {
	cfg := p.EffectiveConfig()
	if !cfg.Enabled {
		return
	}

	if cfg.URL != "" && strings.TrimSpace(cfg.APIKey) != "" {
		snap, err := p.fetchRPC(ctx, cfg)
		if err == nil {
			p.set(snap)
			return
		}
		log.Printf("komari rpc failed, using fallback: %v", err)
	}

	if snap, err := p.loadFallback(); err == nil {
		p.set(snap)
	}
}

func (p *Poller) loadFallback() (Snapshot, error) {
	cfg := p.cfgGetter()
	file := cfg.FallbackFile
	if file == "" {
		file = "data/komari.json"
	}
	if !filepath.IsAbs(file) {
		file = filepath.Join(p.configDir, file)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return Snapshot{}, err
	}
	var snap Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return Snapshot{}, err
	}
	if snap.Nodes == nil {
		snap.Nodes = map[string]NodeEntry{}
	}
	if snap.Items == nil {
		snap.Items = []NodeItem{}
	}
	snap.Source = "fallback"
	return snap, nil
}

type rpcRequest struct {
	JSONRPC string         `json:"jsonrpc"`
	Method  string         `json:"method"`
	Params  map[string]any `json:"params"`
	ID      int            `json:"id"`
}

type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  any             `json:"error"`
}

type rawNode struct {
	UUID             string `json:"uuid"`
	Name             string `json:"name"`
	Region           string `json:"region"`
	Weight           int    `json:"weight"`
	TrafficLimit     int64  `json:"traffic_limit"`
	TrafficLimitType string `json:"traffic_limit_type"`
}

type rawStatus struct {
	Client       string `json:"client"`
	UUID         string `json:"uuid"`
	Online       bool   `json:"online"`
	NetTotalUp   int64  `json:"net_total_up"`
	NetTotalDown int64  `json:"net_total_down"`
}

func (p *Poller) fetchRPC(ctx context.Context, cfg config.KomariConfig) (Snapshot, error) {
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: cfg.InsecureSkipVerify}, //nolint:gosec
	}
	client := &http.Client{Transport: tr, Timeout: 10 * time.Second}
	endpoint := strings.TrimRight(cfg.URL, "/") + "/api/rpc2"

	call := func(method string) (json.RawMessage, error) {
		body, _ := json.Marshal(rpcRequest{JSONRPC: "2.0", Method: method, Params: map[string]any{}, ID: 1})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "Nook-Komari")
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			return nil, err
		}
		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("rpc %s status %d", method, resp.StatusCode)
		}
		var rr rpcResponse
		if err := json.Unmarshal(raw, &rr); err != nil {
			return nil, err
		}
		if rr.Error != nil {
			return nil, fmt.Errorf("rpc %s error: %v", method, rr.Error)
		}
		return rr.Result, nil
	}

	nodesRaw, err := call("common:getNodes")
	if err != nil {
		return Snapshot{}, err
	}
	statusRaw, err := call("common:getNodesLatestStatus")
	if err != nil {
		return Snapshot{}, err
	}

	nodes := decodeNodes(nodesRaw)
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Weight < nodes[j].Weight })
	statusMap := decodeStatusMap(statusRaw)

	nodesDict := make(map[string]NodeEntry, len(nodes))
	items := make([]NodeItem, 0, len(nodes))

	for _, n := range nodes {
		name := n.Name
		if name == "" {
			name = "Unknown"
		}
		fullName := strings.TrimSpace(n.Region + " " + name)
		key := NodeKey(name)
		st, hasSt := statusMap[n.UUID]

		var entry NodeEntry
		online := hasSt && st.Online
		entry.Online = &online
		if !online {
			entry.Used = "离线"
			entry.Rem = "--"
			entry.Pct = "--"
			entry.Summary = "离线"
		} else {
			used := computeUsed(st.NetTotalUp, st.NetTotalDown, n.TrafficLimitType)
			if n.TrafficLimit > 0 {
				rem := n.TrafficLimit - used
				if rem < 0 {
					rem = 0
				}
				pct := float64(used) / float64(n.TrafficLimit) * 100
				entry.Used = fmtBytes(used)
				entry.Rem = fmtBytes(rem)
				entry.Pct = fmt.Sprintf("%.1f%%", pct)
				entry.Summary = fmt.Sprintf("%s · %.1f%%", entry.Used, pct)
			} else {
				entry.Used = fmtBytes(used)
				entry.Rem = "不限"
				entry.Pct = "--"
				entry.Summary = fmt.Sprintf("%s (不限)", entry.Used)
			}
		}

		nodesDict[key] = entry
		items = append(items, NodeItem{
			Key:     key,
			Name:    fullName,
			Used:    entry.Used,
			Rem:     entry.Rem,
			Pct:     entry.Pct,
			Summary: entry.Summary,
			Online:  entry.Online,
		})
	}

	return Snapshot{
		UpdatedAt: time.Now().Format("15:04"),
		Source:    "rpc",
		Nodes:     nodesDict,
		Items:     items,
	}, nil
}

func decodeNodes(raw json.RawMessage) []rawNode {
	var list []rawNode
	if err := json.Unmarshal(raw, &list); err == nil {
		return list
	}
	var m map[string]rawNode
	if err := json.Unmarshal(raw, &m); err == nil {
		out := make([]rawNode, 0, len(m))
		for _, v := range m {
			out = append(out, v)
		}
		return out
	}
	return nil
}

func decodeStatusMap(raw json.RawMessage) map[string]rawStatus {
	out := map[string]rawStatus{}
	var list []rawStatus
	if err := json.Unmarshal(raw, &list); err == nil {
		for _, s := range list {
			k := s.Client
			if k == "" {
				k = s.UUID
			}
			if k != "" {
				out[k] = s
			}
		}
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

func computeUsed(up, down int64, ltype string) int64 {
	switch strings.ToLower(ltype) {
	case "max":
		if up > down {
			return up
		}
		return down
	case "min":
		if up < down {
			return up
		}
		return down
	case "up":
		return up
	case "down":
		return down
	default:
		return up + down
	}
}

func fmtBytes(b int64) string {
	const (
		MB = 1024 * 1024
		GB = 1024 * MB
		TB = 1024 * GB
	)
	fb := float64(b)
	switch {
	case b >= TB:
		return fmt.Sprintf("%.2fT", fb/TB)
	case b >= GB:
		return fmt.Sprintf("%.1fG", fb/GB)
	default:
		return fmt.Sprintf("%.0fM", fb/MB)
	}
}

func NodeKey(name string) string {
	low := strings.ToLower(name)
	switch {
	case strings.Contains(low, "ciallo"):
		return "ciallo_de"
	case strings.Contains(low, "zgo") && strings.Contains(low, "hk"):
		return "zgo_hk"
	case strings.Contains(low, "zgo") && strings.Contains(low, "la"):
		return "zgo_la"
	case strings.Contains(low, "zgo") && (strings.Contains(low, "de") || strings.Contains(low, "frankfurt")):
		return "zgo_de"
	}
	k := strings.Trim(nonAlnumRe.ReplaceAllString(low, "_"), "_")
	if k == "" {
		return "unknown"
	}
	return k
}

func (p *Poller) set(s Snapshot) {
	p.mu.Lock()
	p.snapshot = s
	p.mu.Unlock()
}

func (p *Poller) Get() Snapshot {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.snapshot
}
