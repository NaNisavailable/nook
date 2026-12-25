package config

import (
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"gopkg.in/yaml.v3"
)

type AppConfig struct {
	Title        string        `yaml:"title" json:"title"`
	DefaultTheme string        `yaml:"default_theme" json:"default_theme"`
	Search       SearchConfig  `yaml:"search" json:"search"`
	Network      NetworkConfig `yaml:"network" json:"network"`
	Host         HostConfig    `yaml:"host" json:"host"`
	Docker       DockerConfig  `yaml:"docker" json:"docker"`
	Komari       KomariConfig  `yaml:"komari" json:"-"`
}

type SearchConfig struct {
	DefaultProvider string `yaml:"default_provider" json:"default_provider"`
	OpenInNewTab    bool   `yaml:"open_in_new_tab" json:"open_in_new_tab"`
	Suggestions     bool   `yaml:"suggestions" json:"suggestions"`
}

type NetworkConfig struct {
	LANHosts    []string `yaml:"lan_hosts" json:"lan_hosts"`
	RemoteHosts []string `yaml:"remote_hosts" json:"remote_hosts"`
}

type HostConfig struct {
	Label               string `yaml:"label" json:"label"`
	DiskPath            string `yaml:"disk_path" json:"disk_path"`
	PollIntervalSeconds int    `yaml:"poll_interval_seconds" json:"poll_interval_seconds"`
}

type DockerConfig struct {
	Enabled             bool   `yaml:"enabled" json:"enabled"`
	Socket              string `yaml:"socket" json:"-"`
	PollIntervalSeconds int    `yaml:"poll_interval_seconds" json:"poll_interval_seconds"`
}

// KomariConfig: URL/API key come only from KOMARI_URL / KOMARI_API_KEY
// env (.env); config.yaml only tunes polling.
type KomariConfig struct {
	InsecureSkipVerify  bool `yaml:"insecure_skip_verify"`
	PollIntervalSeconds int  `yaml:"poll_interval_seconds"`
}

type ServicesFile struct {
	Groups []ServiceGroup `yaml:"groups" json:"groups"`
}

type ServiceGroup struct {
	Name    string        `yaml:"name" json:"name"`
	Icon    string        `yaml:"icon" json:"icon,omitempty"`
	Layout  string        `yaml:"layout" json:"layout,omitempty"`
	Columns int           `yaml:"columns" json:"columns,omitempty"`
	Items   []ServiceItem `yaml:"items" json:"items"`
}

type ServiceItem struct {
	Name        string `yaml:"name" json:"name"`
	Icon        string `yaml:"icon" json:"icon,omitempty"`
	Description string `yaml:"description" json:"description,omitempty"`
	URLRemote   string `yaml:"url_remote" json:"url_remote,omitempty"`
	URLLAN      string `yaml:"url_lan" json:"url_lan,omitempty"`
	Container   string `yaml:"container" json:"container,omitempty"`
	KomariKey   string `yaml:"komari_key" json:"komari_key,omitempty"`
}

type BookmarksFile struct {
	Groups []BookmarkGroup `yaml:"groups" json:"groups"`
}

type BookmarkGroup struct {
	Name  string         `yaml:"name" json:"name"`
	Items []BookmarkItem `yaml:"items" json:"items"`
}

type BookmarkItem struct {
	Name string `yaml:"name" json:"name"`
	Icon string `yaml:"icon" json:"icon,omitempty"`
	URL  string `yaml:"url" json:"url"`
}

type Snapshot struct {
	Config    AppConfig       `json:"config"`
	Services  []ServiceGroup  `json:"services"`
	Bookmarks []BookmarkGroup `json:"bookmarks"`
	Version   int64           `json:"version"`
}

type Store struct {
	dir      string
	mu       sync.RWMutex
	snapshot Snapshot
	stopCh   chan struct{}
}

func NewStore(dir string) (*Store, error) {
	s := &Store{
		dir:    dir,
		stopCh: make(chan struct{}),
	}
	if err := s.Reload(); err != nil {
		return nil, err
	}
	return s, nil
}

func defaultAppConfig() AppConfig {
	return AppConfig{
		Title:        "Nook",
		DefaultTheme: "paper",
		Search: SearchConfig{
			DefaultProvider: "google",
			OpenInNewTab:    true,
			Suggestions:     true,
		},
		Network: NetworkConfig{
			LANHosts: []string{
				"localhost", "127.0.0.1", "::1",
				"192.168.*", "10.*",
				"172.16.*", "172.17.*", "172.18.*", "172.19.*",
				"172.20.*", "172.21.*", "172.22.*", "172.23.*", "172.24.*",
				"172.25.*", "172.26.*", "172.27.*", "172.28.*", "172.29.*",
				"172.30.*", "172.31.*", "*.local",
			},
			RemoteHosts: []string{"home.nas", "*.nas", "*.ts.net"},
		},
		Host: HostConfig{
			Label:               "群晖状态",
			DiskPath:            "/",
			PollIntervalSeconds: 3,
		},
		Docker: DockerConfig{
			Enabled:             true,
			Socket:              "/var/run/docker.sock",
			PollIntervalSeconds: 5,
		},
		Komari: KomariConfig{
			InsecureSkipVerify:  false,
			PollIntervalSeconds: 300,
		},
	}
}

func readYAML(path string, dst any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := yaml.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

func (s *Store) Reload() error {
	cfg := defaultAppConfig()
	if err := readYAML(filepath.Join(s.dir, "config.yaml"), &cfg); err != nil && !os.IsNotExist(err) {
		return err
	}
	if cfg.Host.PollIntervalSeconds <= 0 {
		cfg.Host.PollIntervalSeconds = 3
	}
	if cfg.Docker.PollIntervalSeconds <= 0 {
		cfg.Docker.PollIntervalSeconds = 5
	}
	if cfg.Komari.PollIntervalSeconds <= 0 {
		cfg.Komari.PollIntervalSeconds = 300
	}
	if cfg.Host.DiskPath == "" {
		cfg.Host.DiskPath = "/"
	}
	if cfg.Search.DefaultProvider == "" {
		cfg.Search.DefaultProvider = "google"
	}

	var svcs ServicesFile
	if err := readYAML(filepath.Join(s.dir, "services.yaml"), &svcs); err != nil && !os.IsNotExist(err) {
		return err
	}
	if svcs.Groups == nil {
		svcs.Groups = []ServiceGroup{}
	}
	for i := range svcs.Groups {
		if svcs.Groups[i].Items == nil {
			svcs.Groups[i].Items = []ServiceItem{}
		}
	}

	var bms BookmarksFile
	if err := readYAML(filepath.Join(s.dir, "bookmarks.yaml"), &bms); err != nil && !os.IsNotExist(err) {
		return err
	}
	if bms.Groups == nil {
		bms.Groups = []BookmarkGroup{}
	}
	for i := range bms.Groups {
		if bms.Groups[i].Items == nil {
			bms.Groups[i].Items = []BookmarkItem{}
		}
	}

	s.mu.Lock()
	s.snapshot = Snapshot{
		Config:    cfg,
		Services:  svcs.Groups,
		Bookmarks: bms.Groups,
		Version:   s.snapshot.Version + 1,
	}
	s.mu.Unlock()
	return nil
}

func (s *Store) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshot
}

func (s *Store) Watch() error {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	if err := watcher.Add(s.dir); err != nil {
		_ = watcher.Close()
		return err
	}

	go func() {
		defer watcher.Close()
		var timer *time.Timer
		defer func() {
			if timer != nil {
				timer.Stop()
			}
		}()
		trigger := func() {
			if timer != nil {
				timer.Stop()
			}
			timer = time.AfterFunc(200*time.Millisecond, func() {
				if err := s.Reload(); err != nil {
					log.Printf("config reload failed: %v", err)
					return
				}
				log.Printf("config reloaded (v%d)", s.Snapshot().Version)
			})
		}

		for {
			select {
			case ev, ok := <-watcher.Events:
				if !ok {
					return
				}
				base := filepath.Base(ev.Name)
				if base == "config.yaml" || base == "services.yaml" || base == "bookmarks.yaml" {
					if ev.Has(fsnotify.Write) || ev.Has(fsnotify.Create) || ev.Has(fsnotify.Rename) {
						trigger()
					}
				}
			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				log.Printf("config watcher error: %v", err)
			case <-s.stopCh:
				return
			}
		}
	}()
	return nil
}

func (s *Store) Close() {
	select {
	case <-s.stopCh:
	default:
		close(s.stopCh)
	}
}

func (s *Store) Dir() string {
	return s.dir
}

func stripPort(hostHeader string) string {
	h := strings.TrimSpace(strings.ToLower(hostHeader))
	if h == "" {
		return ""
	}
	if parsed, _, err := net.SplitHostPort(h); err == nil {
		return strings.Trim(parsed, "[]")
	}
	return strings.Trim(h, "[]")
}

func matchPattern(host, pattern string) bool {
	p := strings.TrimSpace(strings.ToLower(pattern))
	if p == "" {
		return false
	}
	if strings.HasPrefix(p, "*.") {
		suffix := p[1:] // ".nas"
		return strings.HasSuffix(host, suffix) || host == strings.TrimPrefix(suffix, ".")
	}
	if strings.HasSuffix(p, "*") {
		return strings.HasPrefix(host, strings.TrimSuffix(p, "*"))
	}
	return host == p
}

// DetectNetworkMode returns "lan" or "remote" based on the incoming Host header.
func (s *Store) DetectNetworkMode(hostHeader string) string {
	host := stripPort(hostHeader)
	if host == "" {
		return "lan"
	}

	cfg := s.Snapshot().Config.Network
	for _, p := range cfg.RemoteHosts {
		if matchPattern(host, p) {
			return "remote"
		}
	}
	for _, p := range cfg.LANHosts {
		if matchPattern(host, p) {
			return "lan"
		}
	}

	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
			return "lan"
		}
		return "remote"
	}

	return "remote"
}
