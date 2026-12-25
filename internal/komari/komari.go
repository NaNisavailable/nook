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

type Poller struct {
	cfgGetter      func() config.KomariConfig
	envURL         string
	envAPIKey      string
	envInsecure    *bool
	clientMu       sync.Mutex
	httpClient     *http.Client
	httpTransport  *http.Transport
	clientInsecure bool
	mu             sync.RWMutex
	snapshot       Snapshot
}

func (p *Poller) getClient(insecure bool) *http.Client {
	p.clientMu.Lock()
	defer p.clientMu.Unlock()
	if p.httpClient != nil && p.clientInsecure == insecure {
		return p.httpClient
	}
	if p.httpTransport != nil {
		p.httpTransport.CloseIdleConnections()
	}
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: insecure}, //nolint:gosec
	}
	p.httpTransport = tr
	p.httpClient = &http.Client{Transport: tr, Timeout: 10 * time.Second}
	p.clientInsecure = insecure
	return p.httpClient
}

var nonAlnumRe = regexp.MustCompile(`[^a-z0-9]+`)

func parseOptionalBoolEnv(name string) *bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "1", "true", "yes":
		v := true
		return &v
	case "0", "false", "no":
		v := false
		return &v
	default:
		return nil
	}
}

func NewPoller(cfgGetter func() config.KomariConfig) *Poller {
	return &Poller{
		cfgGetter:   cfgGetter,
		envURL:      strings.TrimRight(strings.TrimSpace(os.Getenv("KOMARI_URL")), "/"),
		envAPIKey:   strings.TrimSpace(os.Getenv("KOMARI_API_KEY")),
		envInsecure: parseOptionalBoolEnv("KOMARI_INSECURE_SKIP_VERIFY"),
		snapshot: Snapshot{
			Source: "empty",
			Nodes:  map[string]NodeEntry{},
			Items:  []NodeItem{},
		},
	}
}

// EffectiveConfig: URL and API key come only from KOMARI_URL /
// KOMARI_API_KEY env (.env). KOMARI_INSECURE_SKIP_VERIFY overrides
// config.yaml's insecure_skip_verify when set; config.yaml's url/api_key
// fields are ignored.
type effectiveConfig struct {
	Enabled             bool
	URL                 string
	APIKey              string
	InsecureSkipVerify  bool
	PollIntervalSeconds int
}

func (p *Poller) EffectiveConfig() effectiveConfig {
	cfg := p.cfgGetter()
	insecure := cfg.InsecureSkipVerify
	if p.envInsecure != nil {
		insecure = *p.envInsecure
	}
	return effectiveConfig{
		Enabled:             p.envURL != "" && p.envAPIKey != "",
		URL:                 p.envURL,
		APIKey:              p.envAPIKey,
		InsecureSkipVerify:  insecure,
		PollIntervalSeconds: cfg.PollIntervalSeconds,
	}
}

func (p *Poller) Start(ctx context.Context) {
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
	snap, err := p.fetchRPC(ctx, cfg)
	if err != nil {
		log.Printf("komari rpc failed: %v", err)
		return
	}
	p.set(snap)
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

func (p *Poller) fetchRPC(ctx context.Context, cfg effectiveConfig) (Snapshot, error) {
	client := p.getClient(cfg.InsecureSkipVerify)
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

	var (
		nodesRaw  json.RawMessage
		statusRaw json.RawMessage
		nodesErr  error
		statusErr error
		wg        sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		nodesRaw, nodesErr = call("common:getNodes")
	}()
	go func() {
		defer wg.Done()
		statusRaw, statusErr = call("common:getNodesLatestStatus")
	}()
	wg.Wait()
	if nodesErr != nil {
		return Snapshot{}, nodesErr
	}
	if statusErr != nil {
		return Snapshot{}, statusErr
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
