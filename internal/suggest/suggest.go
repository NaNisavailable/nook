package suggest

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var client = &http.Client{Timeout: 1500 * time.Millisecond}

func Fetch(ctx context.Context, query, provider string) []string {
	q := strings.TrimSpace(query)
	if q == "" {
		return []string{}
	}

	var endpoint string
	switch strings.ToLower(provider) {
	case "bing":
		endpoint = "https://api.bing.com/osjson.aspx?query=" + url.QueryEscape(q)
	case "duckduckgo", "ddg":
		endpoint = "https://duckduckgo.com/ac/?type=list&q=" + url.QueryEscape(q)
	case "baidu":
		endpoint = "https://suggestion.baidu.com/su?p=3&action=opensearch&wd=" + url.QueryEscape(q)
	default:
		endpoint = "https://suggestqueries.google.com/complete/search?client=firefox&q=" + url.QueryEscape(q)
	}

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
	return out
}
