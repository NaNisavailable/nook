package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectNetworkMode(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close()

	if !store.Snapshot().Config.Docker.Enabled {
		t.Errorf("default Docker.Enabled = false, want true")
	}

	cases := []struct {
		host string
		want string
	}{
		{"192.168.1.10:12345", "lan"},
		{"192.168.1.1", "lan"},
		{"10.0.0.5:8080", "lan"},
		{"172.17.0.1:8080", "lan"},
		{"172.200.1.1", "remote"},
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

func TestConfigLoadsServicesAndBookmarks(t *testing.T) {
	dir := t.TempDir()
	var svc, bm strings.Builder
	svc.WriteString("groups:\n")
	bm.WriteString("groups:\n")
	for i := 1; i <= 5; i++ {
		fmt.Fprintf(&svc, "  - name: \"group-%d\"\n    items:\n      - name: \"svc-%d\"\n        url_lan: \"http://192.168.1.%d\"\n        url_remote: \"https://svc-%d.example.com\"\n", i, i, 10+i, i)
		fmt.Fprintf(&bm, "  - name: \"bm-%d\"\n    items:\n      - name: \"link-%d\"\n        url: \"https://example.com/%d\"\n", i, i, i)
	}
	if err := os.WriteFile(filepath.Join(dir, "services.yaml"), []byte(svc.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bookmarks.yaml"), []byte(bm.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(dir)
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

func TestReloadPreservesSnapshotAndNormalizesNilSlices(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "services.yaml"), []byte("groups:\n  - name: Empty\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	defer store.Close()

	snap := store.Snapshot()
	if snap.Services == nil || len(snap.Services) != 1 || snap.Services[0].Items == nil {
		t.Fatalf("expected non-nil empty slices, got %+v", snap.Services)
	}
	if snap.Bookmarks == nil {
		t.Fatalf("expected non-nil empty bookmarks slice")
	}

	// Malformed YAML returns error and preserves previous snapshot.
	if err := os.WriteFile(filepath.Join(dir, "services.yaml"), []byte("groups: [broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := store.Reload(); err == nil {
		t.Fatal("expected Reload error on malformed YAML")
	}
	if len(store.Snapshot().Services) != 1 {
		t.Fatalf("previous snapshot should be preserved, got %+v", store.Snapshot().Services)
	}
}
