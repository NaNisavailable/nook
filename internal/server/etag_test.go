package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"nook/internal/config"
	"nook/internal/docker"
	"nook/internal/host"
	"nook/internal/komari"
)

func newTestServer(t *testing.T, dir string) (*Server, *config.Store) {
	t.Helper()
	store, err := config.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	staticFS := fstest.MapFS{
		"index.html": {Data: []byte("<html><!--__INLINE_DATA__--></html>")},
	}
	return New(store,
		host.NewPoller(dir, time.Hour),
		docker.NewPoller(false, "", time.Hour),
		komari.NewPoller(dir, func() config.KomariConfig { return config.KomariConfig{} }),
		staticFS, ""), store
}

func TestIndexETagStableAcrossTelemetry(t *testing.T) {
	dir := t.TempDir()
	s, store := newTestServer(t, dir)

	get := func(ifNoneMatch string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if ifNoneMatch != "" {
			req.Header.Set("If-None-Match", ifNoneMatch)
		}
		rec := httptest.NewRecorder()
		if !s.renderIndexHTML(rec, req) {
			t.Fatal("renderIndexHTML returned false")
		}
		return rec
	}

	first := get("")
	etag := first.Header().Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag")
	}
	// Telemetry (updated_at etc.) changes between requests; ETag must not.
	time.Sleep(1100 * time.Millisecond)
	if second := get(""); second.Header().Get("ETag") != etag {
		t.Fatalf("ETag changed across telemetry-only difference: %s -> %s",
			etag, second.Header().Get("ETag"))
	}
	if rec := get(etag); rec.Code != http.StatusNotModified {
		t.Fatalf("If-None-Match status = %d, want 304", rec.Code)
	}

	// Config change must change the ETag and force a 200.
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"),
		[]byte("title: Changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := store.Reload(); err != nil {
		t.Fatal(err)
	}
	rec := get(etag)
	if rec.Code != http.StatusOK || rec.Header().Get("ETag") == etag {
		t.Fatalf("after config change: status=%d etag=%s, want 200 with new ETag",
			rec.Code, rec.Header().Get("ETag"))
	}
}
