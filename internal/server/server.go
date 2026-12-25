package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"nook/internal/config"
	"nook/internal/docker"
	"nook/internal/host"
	"nook/internal/komari"
	"nook/internal/suggest"
)

type cachedAsset struct {
	data        []byte
	gzipData    []byte
	etag        string
	contentType string
}

type Server struct {
	store          *config.Store
	host           *host.Poller
	docker         *docker.Poller
	komari         *komari.Poller
	staticFS       fs.FS
	authKey        string
	startedAt      time.Time
	trustedProxies []*net.IPNet

	loginMu       sync.Mutex
	loginAttempts map[string]*loginAttempt

	// index.html template is embedded and immutable for the process lifetime.
	indexOnce sync.Once
	indexRaw  []byte
	indexErr  error

	// Cached embedded static assets with ETag and pre-compressed gzip bytes.
	assetMu    sync.RWMutex
	assetCache map[string]*cachedAsset
}

func New(store *config.Store, h *host.Poller, d *docker.Poller, k *komari.Poller, staticFS fs.FS, authKey string) *Server {
	return &Server{
		store:          store,
		host:           h,
		docker:         d,
		komari:         k,
		staticFS:       staticFS,
		authKey:        authKey,
		startedAt:      time.Now(),
		trustedProxies: parseTrustedProxies(),
		loginAttempts:  map[string]*loginAttempt{},
		assetCache:     map[string]*cachedAsset{},
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.Handle("POST /api/auth/login", requireCSRFHeader(http.HandlerFunc(s.handleLogin)))
	mux.Handle("POST /api/auth/logout", requireCSRFHeader(http.HandlerFunc(s.handleLogout)))
	mux.Handle("GET /api/bootstrap", s.requireAuth(http.HandlerFunc(s.handleBootstrap)))
	mux.Handle("GET /api/telemetry", s.requireAuth(http.HandlerFunc(s.handleTelemetry)))
	mux.Handle("POST /api/docker/{id}/{action}", s.requireAuth(requireCSRFHeader(http.HandlerFunc(s.handleDockerAction))))
	mux.Handle("GET /api/suggest", s.requireAuth(http.HandlerFunc(s.handleSuggest)))

	mux.Handle("/icons/", s.requireAuth(s.dirHandler("icons", "private, max-age=604800, stale-while-revalidate=2592000")))
	mux.Handle("/custom-wallpapers/", s.requireAuth(s.dirHandler("images", "private, max-age=604800, stale-while-revalidate=2592000")))

	mux.HandleFunc("/", s.handleSPA)

	return securityHeadersMiddleware(gzipMiddleware(mux))
}

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

// requireCSRFHeader blocks cross-port CSRF: SameSite=Lax ignores ports, so
// another service on the same NAS could otherwise POST with our cookie.
// A custom header forces a CORS preflight that simple cross-origin forms
// cannot satisfy.
func requireCSRFHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Requested-With") != "nook" {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "missing X-Requested-With header"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) dirHandler(subdir, cacheControl string) http.Handler {
	baseDir := filepath.Join(s.store.Dir(), subdir)
	prefix := "/icons/"
	if subdir == "images" {
		prefix = "/custom-wallpapers/"
	}
	var (
		mu         sync.Mutex
		root       *os.Root
		fileServer http.Handler
	)
	getRoot := func() (*os.Root, http.Handler, error) {
		mu.Lock()
		defer mu.Unlock()
		if root != nil {
			return root, fileServer, nil
		}
		r, err := os.OpenRoot(baseDir)
		if err != nil {
			return nil, nil, err
		}
		root = r
		fileServer = http.FileServer(http.FS(r.FS()))
		return root, fileServer, nil
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rt, fsHandler, err := getRoot()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		rel := strings.TrimPrefix(path.Clean(r.URL.Path), prefix)
		rel = strings.TrimPrefix(rel, "/")
		if rel == "" || rel == "." {
			http.NotFound(w, r)
			return
		}
		if f, err := rt.Open(rel); err != nil {
			http.NotFound(w, r)
			return
		} else {
			st, stErr := f.Stat()
			_ = f.Close()
			if stErr != nil || st.IsDir() {
				http.NotFound(w, r)
				return
			}
		}
		// Sandbox user-supplied SVGs/HTML so scripts cannot run in Nook's origin.
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "private, max-age=2592000, immutable")
		} else if cacheControl != "" {
			w.Header().Set("Cache-Control", cacheControl)
		}
		http.StripPrefix(prefix, fsHandler).ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"uptime_seconds": int64(time.Since(s.startedAt).Seconds()),
	})
}

func (s *Server) versionIconURL(raw string) string {
	if !strings.HasPrefix(raw, "/icons/") || strings.Contains(raw, "?") {
		return raw
	}
	rel := path.Clean(strings.TrimPrefix(raw, "/icons/"))
	if rel == "" || rel == "." || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, "..") {
		return raw
	}
	info, err := os.Stat(filepath.Join(s.store.Dir(), "icons", filepath.FromSlash(rel)))
	if err != nil || info.IsDir() {
		return raw
	}
	return fmt.Sprintf("%s?v=%d", raw, info.ModTime().UnixNano())
}

func (s *Server) wallpaperVersions() map[string]string {
	root := filepath.Join(s.store.Dir(), "images")
	var out map[string]string
	if err := filepath.WalkDir(root, func(filePath string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if filePath == root {
			return nil
		}
		if strings.HasPrefix(entry.Name(), ".") {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil || info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, filePath)
		if err != nil {
			return err
		}
		if out == nil {
			out = make(map[string]string)
		}
		out["/custom-wallpapers/"+filepath.ToSlash(rel)] = fmt.Sprintf("%d", info.ModTime().UnixNano())
		return nil
	}); err != nil {
		return nil
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (s *Server) versionServices(groups []config.ServiceGroup) []config.ServiceGroup {
	if len(groups) == 0 {
		return groups
	}
	out := make([]config.ServiceGroup, len(groups))
	for i, g := range groups {
		g.Icon = s.versionIconURL(g.Icon)
		if len(g.Items) > 0 {
			items := make([]config.ServiceItem, len(g.Items))
			for j, it := range g.Items {
				it.Icon = s.versionIconURL(it.Icon)
				items[j] = it
			}
			g.Items = items
		}
		out[i] = g
	}
	return out
}

func (s *Server) versionBookmarks(groups []config.BookmarkGroup) []config.BookmarkGroup {
	if len(groups) == 0 {
		return groups
	}
	out := make([]config.BookmarkGroup, len(groups))
	for i, g := range groups {
		if len(g.Items) > 0 {
			items := make([]config.BookmarkItem, len(g.Items))
			for j, it := range g.Items {
				it.Icon = s.versionIconURL(it.Icon)
				items[j] = it
			}
			g.Items = items
		}
		out[i] = g
	}
	return out
}

func (s *Server) buildBootstrapPayload(r *http.Request) map[string]any {
	snap := s.store.Snapshot()
	hostHeader := r.Host
	if s.isTrustedProxy(r.RemoteAddr) {
		if fwd := r.Header.Get("X-Forwarded-Host"); fwd != "" {
			hostHeader = strings.TrimSpace(strings.Split(fwd, ",")[0])
		}
	}
	detectedMode := s.store.DetectNetworkMode(hostHeader)

	payload := map[string]any{
		"config":         snap.Config,
		"services":       s.versionServices(snap.Services),
		"bookmarks":      s.versionBookmarks(snap.Bookmarks),
		"detected_mode":  detectedMode,
		"request_host":   hostHeader,
		"config_version": snap.Version,
		"auth_enabled":   s.authEnabled(),
	}
	if wpVers := s.wallpaperVersions(); len(wpVers) > 0 {
		payload["wallpaper_versions"] = wpVers
	}
	return payload
}

func (s *Server) buildTelemetryPayload() map[string]any {
	now := time.Now()
	return map[string]any{
		"host":            s.host.Get(),
		"docker":          s.docker.Get(),
		"komari":          s.komari.Get(),
		"config_version":  s.store.Snapshot().Version,
		"updated_at":      now.Format("15:04:05"),
		"generated_at_ms": now.UnixMilli(),
	}
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, s.buildBootstrapPayload(r))
}

func (s *Server) handleTelemetry(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("detail") == "1" {
		s.docker.TouchStats()
	} else {
		s.docker.Touch()
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, s.buildTelemetryPayload())
}

func (s *Server) handleDockerAction(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id := r.PathValue("id")
	action := r.PathValue("action")
	if err := s.docker.Action(r.Context(), id, action); err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, docker.ErrInvalidInput) {
			status = http.StatusBadRequest
		} else if errors.Is(err, docker.ErrForbidden) {
			status = http.StatusForbidden
		}
		writeJSON(w, status, map[string]any{
			"ok":    false,
			"error": err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"docker": s.docker.Get(),
	})
}

func (s *Server) handleSuggest(w http.ResponseWriter, r *http.Request) {
	snap := s.store.Snapshot()
	if !snap.Config.Search.Suggestions {
		writeJSON(w, http.StatusOK, map[string]any{"suggestions": []string{}})
		return
	}
	q := r.URL.Query().Get("q")
	provider := r.URL.Query().Get("provider")
	if provider == "" {
		provider = snap.Config.Search.DefaultProvider
	}
	list := suggest.Fetch(r.Context(), q, provider)
	writeJSON(w, http.StatusOK, map[string]any{"suggestions": list})
}

func safeInlineJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("null")
	}
	return bytes.ReplaceAll(b, []byte("</"), []byte("<\\/"))
}

func etagMatches(header, etag string) bool {
	if header == "" {
		return false
	}
	want := strings.TrimPrefix(etag, "W/")
	for _, part := range strings.Split(header, ",") {
		cand := strings.TrimSpace(part)
		if cand == "*" || strings.TrimPrefix(cand, "W/") == want {
			return true
		}
	}
	return false
}

func (s *Server) indexTemplate() ([]byte, error) {
	s.indexOnce.Do(func() {
		if s.staticFS != nil {
			s.indexRaw, s.indexErr = fs.ReadFile(s.staticFS, "index.html")
		}
		if s.indexErr != nil || len(s.indexRaw) == 0 {
			s.indexRaw, s.indexErr = os.ReadFile("frontend/dist/index.html")
		}
	})
	return s.indexRaw, s.indexErr
}

func (s *Server) renderIndexHTML(w http.ResponseWriter, r *http.Request) bool {
	s.docker.Touch()
	raw, err := s.indexTemplate()
	if err != nil || len(raw) == 0 {
		return false
	}

	bootstrapJSON := safeInlineJSON(s.buildBootstrapPayload(r))

	h := sha256.New()
	h.Write(raw)
	h.Write(bootstrapJSON)
	etag := `W/"` + hex.EncodeToString(h.Sum(nil)[:16]) + `"`

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", etag)
	w.Header().Add("Vary", "Cookie")

	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return true
	}

	var script bytes.Buffer
	script.WriteString("<script>window.__BOOTSTRAP__=")
	script.Write(bootstrapJSON)
	script.WriteString(";window.__TELEMETRY__=")
	script.Write(safeInlineJSON(s.buildTelemetryPayload()))
	script.WriteString(";</script>")

	out := bytes.Replace(raw, []byte("<!--__INLINE_DATA__-->"), script.Bytes(), 1)

	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		var buf bytes.Buffer
		gz := gzipPool.Get().(*gzip.Writer)
		gz.Reset(&buf)
		_, _ = gz.Write(out)
		_ = gz.Close()
		gzipPool.Put(gz)
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(buf.Bytes())
		return true
	}

	_, _ = w.Write(out)
	return true
}

func (s *Server) getStaticAsset(cleanPath string) (*cachedAsset, bool) {
	s.assetMu.RLock()
	ent, ok := s.assetCache[cleanPath]
	s.assetMu.RUnlock()
	if ok {
		return ent, true
	}

	data, err := fs.ReadFile(s.staticFS, cleanPath)
	if err != nil {
		return nil, false
	}
	sum := sha256.Sum256(data)
	etag := `"` + hex.EncodeToString(sum[:12]) + `"`
	ct := mime.TypeByExtension(path.Ext(cleanPath))
	if ct == "" {
		ct = http.DetectContentType(data)
	}

	var gzBytes []byte
	ext := strings.ToLower(path.Ext(cleanPath))
	if ext == ".js" || ext == ".css" || ext == ".svg" || ext == ".json" {
		var buf bytes.Buffer
		gz := gzipPool.Get().(*gzip.Writer)
		gz.Reset(&buf)
		_, _ = gz.Write(data)
		_ = gz.Close()
		gzipPool.Put(gz)
		gzBytes = buf.Bytes()
	}

	ent = &cachedAsset{
		data:        data,
		gzipData:    gzBytes,
		etag:        etag,
		contentType: ct,
	}
	s.assetMu.Lock()
	s.assetCache[cleanPath] = ent
	s.assetMu.Unlock()
	return ent, true
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
		return
	}

	cleanPath := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if cleanPath == "" || cleanPath == "." || cleanPath == "index.html" {
		if !s.authenticated(r) {
			s.serveLoginPage(w, r)
			return
		}
		if s.renderIndexHTML(w, r) {
			return
		}
		http.NotFound(w, r)
		return
	}

	if s.staticFS != nil {
		if f, err := s.staticFS.Open(cleanPath); err == nil {
			stat, statErr := f.Stat()
			_ = f.Close()
			if statErr == nil && !stat.IsDir() {
				if strings.HasPrefix(cleanPath, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else if strings.HasPrefix(cleanPath, "wallpapers/") ||
					cleanPath == "nook-logo.webp" ||
					cleanPath == "favicon.png" ||
					cleanPath == "apple-touch-icon.png" {
					w.Header().Set("Cache-Control", "public, max-age=2592000")
				}
				if asset, ok := s.getStaticAsset(cleanPath); ok {
					w.Header().Set("Content-Type", asset.contentType)
					w.Header().Set("ETag", asset.etag)
					if etagMatches(r.Header.Get("If-None-Match"), asset.etag) {
						w.WriteHeader(http.StatusNotModified)
						return
					}
					if len(asset.gzipData) > 0 && r.Header.Get("Range") == "" && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
						w.Header().Set("Content-Encoding", "gzip")
						_, _ = w.Write(asset.gzipData)
						return
					}
					_, _ = w.Write(asset.data)
					return
				}
				http.FileServer(http.FS(s.staticFS)).ServeHTTP(w, r)
				return
			}
		}
	}

	// Fallback to inline-injected index.html for SPA routes.
	if !s.authenticated(r) {
		s.serveLoginPage(w, r)
		return
	}
	if s.renderIndexHTML(w, r) {
		return
	}
	http.NotFound(w, r)
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
