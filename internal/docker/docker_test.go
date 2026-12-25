package docker

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newMockPoller(t *testing.T, fn roundTripFunc) *Poller {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "docker.sock")
	if err := os.WriteFile(sock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	p := NewPoller(true, sock, time.Minute)
	p.client = &http.Client{Transport: fn, Timeout: 2 * time.Second}
	return p
}

func jsonResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestActionValidationAndSelfProtection(t *testing.T) {
	disabled := NewPoller(false, "", time.Second)
	if err := disabled.Action(context.Background(), "abc123456789", "stop"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("disabled Action err = %v, want ErrForbidden", err)
	}

	var calledAction bool
	p := newMockPoller(t, func(r *http.Request) (*http.Response, error) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/containers/json":
			return jsonResp(200, `[
				{"Id":"111111111111aaaa","Names":["/emby"],"Image":"emby/emby","State":"running","Status":"Up 1h"}
			]`), nil
		case r.Method == http.MethodPost && r.URL.Path == "/containers/111111111111/stop":
			calledAction = true
			return jsonResp(204, ""), nil
		default:
			return jsonResp(404, "{}"), nil
		}
	})
	p.collect(context.Background(), false)

	if err := p.Action(context.Background(), "111111111111", "rm"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("unsupported action err = %v, want ErrInvalidInput", err)
	}
	if err := p.Action(context.Background(), "emby", "stop"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("name alias should be rejected, got %v", err)
	}

	// Valid stop action succeeds and refreshes list.
	p.collect(context.Background(), false)
	if err := p.Action(context.Background(), "111111111111", "stop"); err != nil {
		t.Fatalf("valid stop failed: %v", err)
	}
	if !calledAction {
		t.Fatal("expected POST stop endpoint to be called")
	}
}

func TestCollectStatsUnderflowAndPrune(t *testing.T) {
	first := true
	p := newMockPoller(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/containers/json" {
			return jsonResp(200, `[
				{"Id":"aaaaaaaaaaaaaaaa","Names":["/app"],"Image":"app:1","State":"running","Status":"Up 2h"},
				{"Id":"bbbbbbbbbbbbbbbb","Names":["/old"],"Image":"old:1","State":"exited","Status":"Exited"}
			]`), nil
		}
		if strings.HasSuffix(r.URL.Path, "/stats") {
			if first {
				first = false
				// Counter reset (curr < prev) must NOT underflow to huge CPU%.
				return jsonResp(200, `{
					"cpu_stats":{"cpu_usage":{"total_usage":100},"system_cpu_usage":1000,"online_cpus":2},
					"precpu_stats":{"cpu_usage":{"total_usage":500},"system_cpu_usage":2000},
					"memory_stats":{"usage":104857600,"limit":536870912,"stats":{"inactive_file":20971520}}
				}`), nil
			}
			return jsonResp(200, `{
				"cpu_stats":{"cpu_usage":{"total_usage":2000},"system_cpu_usage":10000,"online_cpus":2},
				"precpu_stats":{"cpu_usage":{"total_usage":1000},"system_cpu_usage":6000},
				"memory_stats":{"usage":52428800,"limit":536870912}
			}`), nil
		}
		return jsonResp(404, "{}"), nil
	})

	// Seed a stale prevCPU ID that should be pruned on collect.
	p.prevCPU["dead-container-id"] = cpuSample{total: 1, system: 2}

	p.collect(context.Background(), true)
	snap := p.Get()
	if !snap.Available || !snap.StatsFresh || snap.Running != 1 || snap.Total != 2 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
	if snap.Containers[0].CPUPct != 0 {
		t.Fatalf("underflow produced non-zero CPU%%: %v", snap.Containers[0].CPUPct)
	}
	if snap.Containers[0].MemMB != 80 {
		t.Fatalf("expected InactiveFile-adjusted mem 80 MB, got %v", snap.Containers[0].MemMB)
	}
	if _, exists := p.prevCPU["dead-container-id"]; exists {
		t.Fatal("stale prevCPU entry was not pruned")
	}

	// Second stats poll computes valid CPU delta: (1000 / 4000) * 2 * 100 = 50%.
	p.collect(context.Background(), true)
	if got := p.Get().Containers[0].CPUPct; got != 50 {
		t.Fatalf("expected CPU%% = 50, got %v", got)
	}
}
