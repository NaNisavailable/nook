package komari

import (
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
		return config.KomariConfig{URL: "https://yaml.example.com", APIKey: "yaml-key", PollIntervalSeconds: 60}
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
		return config.KomariConfig{Enabled: true, URL: "https://yaml.example.com", APIKey: "yaml-key"}
	})
	if eff := p.EffectiveConfig(); eff.Enabled || eff.URL != "" || eff.APIKey != "" {
		t.Fatalf("without env komari must be disabled: %+v", eff)
	}
}
