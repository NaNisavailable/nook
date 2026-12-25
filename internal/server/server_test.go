package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"nook/internal/config"
	"nook/internal/docker"
	"nook/internal/host"
	"nook/internal/komari"
)

func newFullTestServer(t *testing.T, authKey string) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	store, err := config.NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Cleanup(store.Close)

	h := host.NewPoller("/", time.Hour)
	d := docker.NewPoller(false, filepath.Join(dir, "missing.sock"), time.Hour)
	k := komari.NewPoller(func() config.KomariConfig { return config.KomariConfig{} })

	static := fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte("<html><!--__INLINE_DATA__--></html>")},
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log('ok');")},
		"logo.webp":     &fstest.MapFile{Data: []byte("RIFFfakewebp")},
	}
	return New(store, h, d, k, static, authKey), dir
}

func TestHandlerAuthAndUnknownAPI(t *testing.T) {
	srv, _ := newFullTestServer(t, "top-secret")
	h := srv.Handler()

	// Unauthenticated / returns login HTML (no inline user data).
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "输入访问 Key") {
		t.Fatalf("unauth / = %d, body=%q", rec.Code, rec.Body.String())
	}

	// Unauthenticated API returns 401.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/bootstrap", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth /api/bootstrap = %d, want 401", rec.Code)
	}

	// Unknown /api/* returns JSON 404 (not SPA HTML).
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/does-not-exist", nil))
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("unknown api = %d, ct=%q", rec.Code, rec.Header().Get("Content-Type"))
	}

	// Security headers present.
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing security headers: %+v", rec.Header())
	}
}

func TestDirHandlerSandboxAndLazyOpen(t *testing.T) {
	srv, dir := newFullTestServer(t, "")
	h := srv.Handler()

	// Directory created AFTER server initialization should still serve cleanly.
	iconsDir := filepath.Join(dir, "icons")
	if err := os.MkdirAll(iconsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(iconsDir, "test.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), 0o644); err != nil {
		t.Fatal(err)
	}

	// Directory listing denied.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/icons/", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("/icons/ listing = %d, want 404", rec.Code)
	}

	// Traversal denied (ServeMux redirects uncleaned path, direct handler returns 404).
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/icons/../config.yaml", nil))
	if rec.Code != http.StatusNotFound && rec.Code != http.StatusMovedPermanently {
		t.Fatalf("traversal = %d, want 404 or 301", rec.Code)
	}
	recEnc := httptest.NewRecorder()
	h.ServeHTTP(recEnc, httptest.NewRequest(http.MethodGet, "/icons/%2e%2e/config.yaml", nil))
	if recEnc.Code == http.StatusOK {
		t.Fatalf("encoded traversal must not return 200")
	}

	// Valid SVG returns sandbox CSP + nosniff.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/icons/test.svg", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("test.svg = %d, want 200", rec.Code)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox") {
		t.Fatalf("missing sandbox CSP, got %q", csp)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff header")
	}
}

func TestGzipAndStaticCaching(t *testing.T) {
	srv, _ := newFullTestServer(t, "")
	h := srv.Handler()

	// Pre-compressed JS returns gzip + ETag, and 304 on If-None-Match.
	req := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("/assets/app.js = %d, ce=%q", rec.Code, rec.Header().Get("Content-Encoding"))
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected ETag on static asset")
	}

	req304 := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
	req304.Header.Set("Accept-Encoding", "gzip")
	req304.Header.Set("If-None-Match", `"other", `+etag)
	rec304 := httptest.NewRecorder()
	h.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("304 check = %d, want 304", rec304.Code)
	}

	// .webp skips gzip.
	reqWebp := httptest.NewRequest(http.MethodGet, "/logo.webp", nil)
	reqWebp.Header.Set("Accept-Encoding", "gzip")
	recWebp := httptest.NewRecorder()
	h.ServeHTTP(recWebp, reqWebp)
	if recWebp.Header().Get("Content-Encoding") == "gzip" {
		t.Fatal("webp must not be gzipped")
	}

	// Range request skips gzip.
	reqRange := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
	reqRange.Header.Set("Accept-Encoding", "gzip")
	reqRange.Header.Set("Range", "bytes=0-3")
	recRange := httptest.NewRecorder()
	h.ServeHTTP(recRange, reqRange)
	if recRange.Header().Get("Content-Encoding") == "gzip" {
		t.Fatal("Range request must not be gzipped")
	}
}

func TestLoginRateLimitAndTrustedProto(t *testing.T) {
	t.Setenv("TRUSTED_PROXIES", "127.0.0.1/32")
	srv, _ := newFullTestServer(t, "secret")
	h := srv.Handler()

	// 5 wrong attempts -> 429 on 6th.
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"key":"bad","days":7}`))
		req.RemoteAddr = "203.0.113.5:1234"
		req.Header.Set("X-Requested-With", "nook")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d = %d, want 401", i+1, rec.Code)
		}
	}
	req6 := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"key":"bad","days":7}`))
	req6.RemoteAddr = "203.0.113.5:1234"
	req6.Header.Set("X-Requested-With", "nook")
	rec6 := httptest.NewRecorder()
	h.ServeHTTP(rec6, req6)
	if rec6.Code != http.StatusTooManyRequests {
		t.Fatalf("6th attempt = %d, want 429", rec6.Code)
	}

	// Spoofed X-Real-IP behind trusted proxy cannot bypass XFF rate limit.
	reqSpoof := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"key":"secret","days":7}`))
	reqSpoof.RemoteAddr = "127.0.0.1:1234"
	reqSpoof.Header.Set("X-Forwarded-For", "198.51.100.1, 203.0.113.5")
	reqSpoof.Header.Set("X-Real-IP", "1.2.3.4")
	reqSpoof.Header.Set("X-Requested-With", "nook")
	recSpoof := httptest.NewRecorder()
	h.ServeHTTP(recSpoof, reqSpoof)
	if recSpoof.Code != http.StatusTooManyRequests {
		t.Fatalf("spoofed X-Real-IP should still be rate-limited, got %d", recSpoof.Code)
	}

	// Trusted proxy X-Forwarded-Proto=https sets Secure cookie.
	reqOK := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"key":"secret","days":7}`))
	reqOK.RemoteAddr = "127.0.0.1:1234"
	reqOK.Header.Set("X-Forwarded-For", "203.0.113.99")
	reqOK.Header.Set("X-Forwarded-Proto", "https")
	reqOK.Header.Set("X-Requested-With", "nook")
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("valid login = %d, want 200", recOK.Code)
	}
	if cs := recOK.Result().Cookies(); len(cs) != 1 || !cs[0].Secure {
		t.Fatalf("expected Secure cookie, got %+v", cs)
	}
}

func TestIconMtimeVersioningAndImmutableCache(t *testing.T) {
	srv, dir := newFullTestServer(t, "")
	iconDir := filepath.Join(dir, "icons")
	if err := os.MkdirAll(iconDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	iconPath := filepath.Join(iconDir, "app.png")
	if err := os.WriteFile(iconPath, []byte("png1"), 0o644); err != nil {
		t.Fatalf("WriteFile icon: %v", err)
	}
	t1 := time.Unix(1700000100, 0)
	if err := os.Chtimes(iconPath, t1, t1); err != nil {
		t.Fatalf("Chtimes t1: %v", err)
	}

	servicesYAML := `groups:
  - name: "Tools"
    icon: "/icons/app.png"
    items:
      - name: "Local"
        icon: "/icons/app.png"
      - name: "Remote"
        icon: "https://example.com/icon.png"
`
	bookmarksYAML := `groups:
  - name: "Bookmarks"
    items:
      - name: "BM"
        icon: "/icons/app.png"
        url: "https://example.com"
`
	if err := os.WriteFile(filepath.Join(dir, "services.yaml"), []byte(servicesYAML), 0o644); err != nil {
		t.Fatalf("WriteFile services: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bookmarks.yaml"), []byte(bookmarksYAML), 0o644); err != nil {
		t.Fatalf("WriteFile bookmarks: %v", err)
	}
	if err := srv.store.Reload(); err != nil {
		t.Fatalf("Reload: %v", err)
	}

	h := srv.Handler()
	fetchBootstrap := func() (svcGroupIcon, svcItemIcon, remoteIcon, bmIcon string) {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/bootstrap", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("bootstrap = %d", rec.Code)
		}
		var payload struct {
			Services []struct {
				Icon  string `json:"icon"`
				Items []struct {
					Icon string `json:"icon"`
				} `json:"items"`
			} `json:"services"`
			Bookmarks []struct {
				Items []struct {
					Icon string `json:"icon"`
				} `json:"items"`
			} `json:"bookmarks"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return payload.Services[0].Icon, payload.Services[0].Items[0].Icon, payload.Services[0].Items[1].Icon, payload.Bookmarks[0].Items[0].Icon
	}

	gIcon, iIcon, rIcon, bIcon := fetchBootstrap()
	wantV1 := "/icons/app.png?v=1700000100"
	if gIcon != wantV1 || iIcon != wantV1 || bIcon != wantV1 {
		t.Fatalf("want %q for local icons, got group=%q item=%q bm=%q", wantV1, gIcon, iIcon, bIcon)
	}
	if rIcon != "https://example.com/icon.png" {
		t.Fatalf("external icon should stay untouched, got %q", rIcon)
	}

	// Updating mtime changes ?v= immediately on next bootstrap.
	t2 := time.Unix(1700000200, 0)
	if err := os.Chtimes(iconPath, t2, t2); err != nil {
		t.Fatalf("Chtimes t2: %v", err)
	}
	gIcon2, iIcon2, _, bIcon2 := fetchBootstrap()
	wantV2 := "/icons/app.png?v=1700000200"
	if gIcon2 != wantV2 || iIcon2 != wantV2 || bIcon2 != wantV2 {
		t.Fatalf("want %q after mtime bump, got group=%q item=%q bm=%q", wantV2, gIcon2, iIcon2, bIcon2)
	}

	// Versioned icon request gets 30-day immutable cache header.
	recIcon := httptest.NewRecorder()
	h.ServeHTTP(recIcon, httptest.NewRequest(http.MethodGet, wantV2, nil))
	if recIcon.Code != http.StatusOK {
		t.Fatalf("GET %s = %d", wantV2, recIcon.Code)
	}
	if cc := recIcon.Header().Get("Cache-Control"); cc != "private, max-age=2592000, immutable" {
		t.Fatalf("Cache-Control = %q, want private, max-age=2592000, immutable", cc)
	}
}
