package komari

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"nook/internal/config"
)

func TestNodeKey(t *testing.T) {
	if got := NodeKey("CialloNet Frankfurt 9929"); got != "ciallo_de" {
		t.Errorf("NodeKey ciallo = %q", got)
	}
	if got := NodeKey("ZgoCloud HK"); got != "zgo_hk" {
		t.Errorf("NodeKey zgo_hk = %q", got)
	}
	if got := NodeKey("ZgoCloud LA"); got != "zgo_la" {
		t.Errorf("NodeKey zgo_la = %q", got)
	}
	if got := NodeKey("ZgoCloud DE Frankfurt"); got != "zgo_de" {
		t.Errorf("NodeKey zgo_de = %q", got)
	}
}

func TestEnvOnlyConfig(t *testing.T) {
	t.Setenv("KOMARI_URL", "https://env.example.com/")
	t.Setenv("KOMARI_API_KEY", "env-key")
	p := NewPoller(func() config.KomariConfig {
		// config.yaml url/api_key must be ignored; interval is kept.
		return config.KomariConfig{PollIntervalSeconds: 60}
	})
	eff := p.EffectiveConfig()
	if !eff.Enabled || eff.URL != "https://env.example.com" || eff.APIKey != "env-key" || eff.PollIntervalSeconds != 60 {
		t.Fatalf("unexpected effective config: %+v", eff)
	}
}

func TestNoEnvDisabled(t *testing.T) {
	t.Setenv("KOMARI_URL", "")
	t.Setenv("KOMARI_API_KEY", "")
	p := NewPoller(func() config.KomariConfig {
		return config.KomariConfig{}
	})
	if eff := p.EffectiveConfig(); eff.Enabled || eff.URL != "" || eff.APIKey != "" {
		t.Fatalf("without env komari must be disabled: %+v", eff)
	}
}

func TestEnvInsecureSkipVerifyOverride(t *testing.T) {
	t.Setenv("KOMARI_URL", "https://env.example.com")
	t.Setenv("KOMARI_API_KEY", "env-key")

	t.Setenv("KOMARI_INSECURE_SKIP_VERIFY", "true")
	pTrue := NewPoller(func() config.KomariConfig {
		return config.KomariConfig{InsecureSkipVerify: false}
	})
	if !pTrue.EffectiveConfig().InsecureSkipVerify {
		t.Fatal("expected KOMARI_INSECURE_SKIP_VERIFY=true to override config false")
	}

	t.Setenv("KOMARI_INSECURE_SKIP_VERIFY", "false")
	pFalse := NewPoller(func() config.KomariConfig {
		return config.KomariConfig{InsecureSkipVerify: true}
	})
	if pFalse.EffectiveConfig().InsecureSkipVerify {
		t.Fatal("expected KOMARI_INSECURE_SKIP_VERIFY=false to override config true")
	}
}

func TestFetchRPCAndMath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req rpcRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "common:getNodes":
			_, _ = w.Write([]byte(`{"result":[{"uuid":"u1","name":"ZgoCloud HK","region":"HK","weight":1,"traffic_limit":107374182400,"traffic_limit_type":"max"}]}`))
		case "common:getNodesLatestStatus":
			_, _ = w.Write([]byte(`{"result":[{"client":"u1","online":true,"net_total_up":10737418240,"net_total_down":53687091200}]}`))
		default:
			_, _ = w.Write([]byte(`{"error":"unknown"}`))
		}
	}))
	defer srv.Close()

	t.Setenv("KOMARI_URL", srv.URL)
	t.Setenv("KOMARI_API_KEY", "k")
	p := NewPoller(func() config.KomariConfig { return config.KomariConfig{PollIntervalSeconds: 60} })
	snap, err := p.fetchRPC(context.Background(), p.EffectiveConfig())
	if err != nil {
		t.Fatalf("fetchRPC: %v", err)
	}
	entry, ok := snap.Nodes["zgo_hk"]
	if !ok || !strings.Contains(entry.Pct, "50.0%") {
		t.Fatalf("unexpected entry: %+v", entry)
	}
	if computeUsed(10, 20, "max") != 20 || computeUsed(10, 20, "min") != 10 || computeUsed(10, 20, "up") != 10 || computeUsed(10, 20, "down") != 20 || computeUsed(10, 20, "sum") != 30 {
		t.Fatal("computeUsed mismatch")
	}
	if fmtBytes(512*1024*1024) != "512M" || fmtBytes(2*1024*1024*1024) != "2.0G" {
		t.Fatal("fmtBytes mismatch")
	}
}
