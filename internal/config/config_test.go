package config

import (
	"path/filepath"
	"testing"
)

func TestDetectNetworkMode(t *testing.T) {
	store, err := NewStore(filepath.Join("..", "..", "config"))
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close()

	cases := []struct {
		host string
		want string
	}{
		{"192.168.1.10:12345", "lan"},
		{"192.168.1.1", "lan"},
		{"10.0.0.5:8080", "lan"},
		{"172.17.0.1:8080", "lan"},
		{"localhost:8080", "lan"},
		{"127.0.0.1:18080", "lan"},
		{"nas.local:8080", "lan"},
		{"home.nas:666", "remote"},
		{"dsm.nas:666", "remote"},
		{"nas.example.ts.net:12345", "remote"},
		{"dash.example.com", "remote"},
	}

	for _, tc := range cases {
		if got := store.DetectNetworkMode(tc.host); got != tc.want {
			t.Errorf("DetectNetworkMode(%q) = %q, want %q", tc.host, got, tc.want)
		}
	}
}

func TestConfigLoadsMigratedServicesAndBookmarks(t *testing.T) {
	store, err := NewStore(filepath.Join("..", "..", "config"))
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close()

	snap := store.Snapshot()
	if len(snap.Services) != 5 {
		t.Fatalf("expected 5 service groups, got %d", len(snap.Services))
	}
	if len(snap.Bookmarks) != 5 {
		t.Fatalf("expected 5 bookmark groups, got %d", len(snap.Bookmarks))
	}
}
