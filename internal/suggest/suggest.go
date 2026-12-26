package suggest

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	maxQueryLen = 256
	cacheTTL    = 60 * time.Second
	cacheMaxLen = 128
)

var client = &http.Client{
	Timeout: 1500 * time.Millisecond,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

type cacheEntry struct {
	items   []string
	expires time.Time
}

var (
	cacheMu sync.Mutex
	cache   = map[string]cacheEntry{}
)

func getCached(key string) ([]string, bool) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	ent, ok := cache[key]
	if !ok || time.Now().After(ent.expires) {
		if ok {
			delete(cache, key)
		}
		return nil, false
	}
	out := make([]string, len(ent.items))
	copy(out, ent.items)
	return out, true
}

func setCached(key string, items []string) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	now := time.Now()
	if len(cache) >= cacheMaxLen {
		for k, v := range cache {
			if now.After(v.expires) {
				delete(cache, k)
			}
		}
		if len(cache) >= cacheMaxLen {
			for k := range cache {
				delete(cache, k)
				break
			}
		}
	}
	cp := make([]string, len(items))
	copy(cp, items)
	cache[key] = cacheEntry{items: cp, expires: now.Add(cacheTTL)}
}

var buildEndpoint = defaultEndpoint

func defaultEndpoint(prov, q string) string {
	switch prov {
	case "bing":
		return "https://api.bing.com/osjson.aspx?query=" + url.QueryEscape(q)
	case "duckduckgo", "ddg":
		return "https://duckduckgo.com/ac/?type=list&q=" + url.QueryEscape(q)
	case "baidu":
		return "https://suggestion.baidu.com/su?p=3&action=opensearch&wd=" + url.QueryEscape(q)
	default:
		return "https://suggestqueries.google.com/complete/search?client=firefox&q=" + url.QueryEscape(q)
	}
}

func Fetch(ctx context.Context, query, provider string) []string {
	q := strings.TrimSpace(query)
	if q == "" {
		return []string{}
	}
	if runes := []rune(q); len(runes) > maxQueryLen {
		q = string(runes[:maxQueryLen])
	}

	prov := strings.ToLower(provider)
	if prov == "github" {
		return []string{}
	}
	cacheKey := prov + "\x00" + strings.ToLower(q)
	if hit, ok := getCached(cacheKey); ok {
		return hit
	}

	endpoint := buildEndpoint(prov, q)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return []string{}
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 Nook")

	resp, err := client.Do(req)
	if err != nil {
		return []string{}
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return []string{}
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return []string{}
	}

	// OpenSearch array format: ["query", ["suggestion1", "suggestion2", ...]]
	var arr []json.RawMessage
	if err := json.Unmarshal(body, &arr); err != nil || len(arr) < 2 {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal(arr[1], &out); err != nil {
		return []string{}
	}
	if len(out) > 6 {
		out = out[:6]
	}
	setCached(cacheKey, out)
	return out
}
