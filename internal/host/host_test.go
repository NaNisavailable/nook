package host

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"nook/internal/config"
)

func TestRound1(t *testing.T) {
	if got := round1(12.34); got != 12.3 {
		t.Fatalf("round1(12.34) = %v, want 12.3", got)
	}
	if got := round1(12.36); got != 12.4 {
		t.Fatalf("round1(12.36) = %v, want 12.4", got)
	}
}

func TestPollerCollectAndDynamicConfig(t *testing.T) {
	var calls atomic.Int32
	p := NewDynamicPoller(func() config.HostConfig {
		calls.Add(1)
		return config.HostConfig{
			DiskPath:            "/",
			PollIntervalSeconds: 60,
		}
	})
	p.collect(context.Background())

	st := p.Get()
	if !st.Available {
		t.Fatalf("expected host stats to be available: %+v", st)
	}
	if st.MemTotalGB <= 0 {
		t.Fatalf("expected MemTotalGB > 0, got %+v", st)
	}
	if st.DiskTotalGB <= 0 {
		t.Fatalf("expected DiskTotalGB > 0, got %+v", st)
	}
	if st.UpdatedAt == "" {
		t.Fatalf("expected UpdatedAt to be set")
	}
	if calls.Load() == 0 {
		t.Fatalf("expected dynamic config getter to be called")
	}

	// Empty config falls back to safe defaults.
	def := NewDynamicPoller(func() config.HostConfig { return config.HostConfig{} })
	diskPath, interval := def.currentConfig()
	if diskPath != "/" || interval != 3*time.Second {
		t.Fatalf("default currentConfig = (%q, %v), want (\"/\", 3s)", diskPath, interval)
	}

	// Legacy NewPoller wrapper stays functional.
	legacy := NewPoller("/", 10*time.Second)
	lp, li := legacy.currentConfig()
	if lp != "/" || li != 10*time.Second {
		t.Fatalf("legacy currentConfig = (%q, %v), want (\"/\", 10s)", lp, li)
	}
}
