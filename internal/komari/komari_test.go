package komari

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"nook/internal/config"
)

func TestNodeKeyAndFallback(t *testing.T) {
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

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	fixture := `{"nodes":{"ciallo_de":{"used":"1.00 GB","rem":"9.00 GB","pct":"10%","summary":"ok"}}}`
	if err := os.WriteFile(filepath.Join(dir, "data", "komari.json"), []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}
	p := NewPoller(dir, func() config.KomariConfig {
		return config.KomariConfig{Enabled: true, FallbackFile: "data/komari.json"}
	})
	snap, err := p.loadFallback()
	if err != nil {
		t.Fatalf("loadFallback failed: %v", err)
	}
	if len(snap.Nodes) == 0 || snap.Nodes["ciallo_de"].Used == "" {
		t.Fatalf("expected populated ciallo_de node, got %+v", snap.Nodes)
	}
	if snap.Source != "fallback" {
		t.Errorf("expected source=fallback, got %q", snap.Source)
	}
}

func TestOverridePersistenceAndMasking(t *testing.T) {
	dir := t.TempDir()
	p := NewPoller(dir, func() config.KomariConfig {
		return config.KomariConfig{Enabled: false, FallbackFile: "data/komari.json"}
	})

	if err := p.UpdateOverride(context.Background(), "https://komari.example.com/", "secret-token-123"); err != nil {
		t.Fatalf("UpdateOverride failed: %v", err)
	}

	st := p.Status()
	if !st.Enabled || !st.HasAPIKey || st.URL != "https://komari.example.com" {
		t.Fatalf("unexpected status: %+v", st)
	}

	info, err := os.Stat(p.overridePath())
	if err != nil {
		t.Fatalf("stat override file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected 0600 perms, got %o", perm)
	}

	// Updating URL alone keeps the existing API key.
	if err := p.UpdateOverride(context.Background(), "https://komari2.example.com", ""); err != nil {
		t.Fatalf("second UpdateOverride failed: %v", err)
	}
	p2 := NewPoller(dir, func() config.KomariConfig {
		return config.KomariConfig{Enabled: false}
	})
	if err := p2.LoadOverride(); err != nil {
		t.Fatalf("LoadOverride failed: %v", err)
	}
	eff := p2.EffectiveConfig()
	if eff.URL != "https://komari2.example.com" || eff.APIKey != "secret-token-123" {
		t.Fatalf("unexpected reloaded effective config: %+v", eff)
	}
}

func TestEnvFallbackPriority(t *testing.T) {
	t.Setenv("KOMARI_URL", "https://env.example.com/")
	t.Setenv("KOMARI_API_KEY", "env-key")
	dir := t.TempDir()
	p := NewPoller(dir, func() config.KomariConfig {
		return config.KomariConfig{Enabled: false, URL: "https://yaml.example.com", APIKey: "yaml-key"}
	})

	// Env beats config.yaml.
	eff := p.EffectiveConfig()
	if !eff.Enabled || eff.URL != "https://env.example.com" || eff.APIKey != "env-key" {
		t.Fatalf("env fallback not applied: %+v", eff)
	}

	// Settings UI override beats env.
	if err := p.UpdateOverride(context.Background(), "https://ui.example.com", "ui-key"); err != nil {
		t.Fatalf("UpdateOverride failed: %v", err)
	}
	eff = p.EffectiveConfig()
	if eff.URL != "https://ui.example.com" || eff.APIKey != "ui-key" {
		t.Fatalf("override should beat env: %+v", eff)
	}
}
