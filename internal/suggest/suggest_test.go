package suggest

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func resetCache() {
	cacheMu.Lock()
	cache = map[string]cacheEntry{}
	cacheMu.Unlock()
}

func TestFetchFastPaths(t *testing.T) {
	resetCache()
	if got := Fetch(context.Background(), "   ", "google"); len(got) != 0 {
		t.Fatalf("empty query = %v, want []", got)
	}
	if got := Fetch(context.Background(), "nook", "github"); len(got) != 0 {
		t.Fatalf("github provider = %v, want []", got)
	}
}

func TestFetchParseLimitTruncateAndCache(t *testing.T) {
	resetCache()
	var hits atomic.Int32
	var lastLen atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		q := r.URL.Query().Get("q")
		lastLen.Store(int32(len([]rune(q))))
		if strings.Contains(q, "fail") {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`["q",["a1","a2","a3","a4","a5","a6","a7","a8"]]`))
	}))
	defer srv.Close()

	orig := buildEndpoint
	buildEndpoint = func(prov, q string) string {
		return srv.URL + "?prov=" + url.QueryEscape(prov) + "&q=" + url.QueryEscape(q)
	}
	defer func() { buildEndpoint = orig }()

	// Limits suggestions to 6 items and caches case-insensitively.
	got1 := Fetch(context.Background(), "Alpha", "google")
	if len(got1) != 6 || got1[0] != "a1" || got1[5] != "a6" {
		t.Fatalf("got1 = %v, want 6 items a1..a6", got1)
	}
	got2 := Fetch(context.Background(), "alpha", "google")
	if len(got2) != 6 || hits.Load() != 1 {
		t.Fatalf("expected cache hit (hits=1), got hits=%d len=%d", hits.Load(), len(got2))
	}

	// Mutating returned slice must not mutate cache.
	got1[0] = "mutated"
	if got3 := Fetch(context.Background(), "alpha", "google"); got3[0] != "a1" {
		t.Fatalf("cache was mutated via caller slice: %v", got3)
	}

	// Queries longer than maxQueryLen runes are truncated.
	longQ := strings.Repeat("你", maxQueryLen+40)
	_ = Fetch(context.Background(), longQ, "google")
	if lastLen.Load() != maxQueryLen {
		t.Fatalf("query rune length = %d, want %d", lastLen.Load(), maxQueryLen)
	}

	// HTTP error returns empty slice without caching failure.
	if errRes := Fetch(context.Background(), "fail-me", "google"); len(errRes) != 0 {
		t.Fatalf("error response = %v, want []", errRes)
	}
}

func TestCacheTTLExpiryAndEviction(t *testing.T) {
	resetCache()
	cacheMu.Lock()
	cache["k-expired"] = cacheEntry{items: []string{"old"}, expires: time.Now().Add(-time.Second)}
	cacheMu.Unlock()
	if _, ok := getCached("k-expired"); ok {
		t.Fatal("expected expired entry to miss")
	}

	for i := 0; i < cacheMaxLen+10; i++ {
		setCached(fmt.Sprintf("k-%d", i), []string{"v"})
	}
	cacheMu.Lock()
	size := len(cache)
	cacheMu.Unlock()
	if size > cacheMaxLen {
		t.Fatalf("cache size = %d, exceeds max %d", size, cacheMaxLen)
	}
}
