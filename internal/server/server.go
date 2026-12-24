package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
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

type Server struct {
	store     *config.Store
	host      *host.Poller
	docker    *docker.Poller
	komari    *komari.Poller
	staticFS  fs.FS
	authKey   string
	startedAt time.Time

	// index.html template is embedded and immutable for the process lifetime.
	indexOnce sync.Once
	indexRaw  []byte
	indexErr  error

	// Last rendered index response, keyed by its content ETag, so repeat
	// requests with identical inline data skip re-compression.
	renderMu   sync.Mutex
	renderETag string
	renderGzip []byte
}

func New(store *config.Store, h *host.Poller, d *docker.Poller, k *komari.Poller, staticFS fs.FS, authKey string) *Server {
	return &Server{
		store:     store,
		host:      h,
		docker:    d,
		komari:    k,
		staticFS:  staticFS,
		authKey:   authKey,
		startedAt: time.Now(),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.Handle("GET /api/bootstrap", s.requireAuth(http.HandlerFunc(s.handleBootstrap)))
	mux.Handle("GET /api/telemetry", s.requireAuth(http.HandlerFunc(s.handleTelemetry)))
	mux.Handle("POST /api/docker/{id}/{action}", s.requireAuth(http.HandlerFunc(s.handleDockerAction)))
	mux.Handle("GET /api/suggest", s.requireAuth(http.HandlerFunc(s.handleSuggest)))
	mux.Handle("GET /api/settings/komari", s.requireAuth(http.HandlerFunc(s.handleGetKomariSettings)))
	mux.Handle("POST /api/settings/komari", s.requireAuth(http.HandlerFunc(s.handlePostKomariSettings)))

	mux.Handle("/icons/", s.requireAuth(s.dirHandler("icons", "private, max-age=2592000")))
	mux.Handle("/custom-wallpapers/", s.requireAuth(s.dirHandler("images", "private, max-age=2592000")))

	mux.HandleFunc("/", s.handleSPA)

	return gzipMiddleware(mux)
}

func (s *Server) dirHandler(subdir, cacheControl string) http.Handler {
	baseDir := filepath.Join(s.store.Dir(), subdir)
	fileServer := http.FileServer(http.Dir(baseDir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cacheControl != "" {
			w.Header().Set("Cache-Control", cacheControl)
		}
		prefix := "/icons/"
		if subdir == "images" {
			prefix = "/custom-wallpapers/"
		}
		http.StripPrefix(prefix, fileServer).ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"uptime_seconds": int64(time.Since(s.startedAt).Seconds()),
	})
}

func (s *Server) buildBootstrapPayload(r *http.Request) map[string]any {
	snap := s.store.Snapshot()
	hostHeader := r.Host
	if fwd := r.Header.Get("X-Forwarded-Host"); fwd != "" {
		hostHeader = strings.TrimSpace(strings.Split(fwd, ",")[0])
	}
	detectedMode := s.store.DetectNetworkMode(hostHeader)

	return map[string]any{
		"config":         snap.Config,
		"services":       snap.Services,
		"bookmarks":      snap.Bookmarks,
		"detected_mode":  detectedMode,
		"request_host":   hostHeader,
		"config_version": snap.Version,
		"auth_enabled":   s.authEnabled(),
	}
}

func (s *Server) buildTelemetryPayload() map[string]any {
	return map[string]any{
		"host":       s.host.Get(),
		"docker":     s.docker.Get(),
		"komari":     s.komari.Get(),
		"updated_at": time.Now().Format("15:04:05"),
	}
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, s.buildBootstrapPayload(r))
}

func (s *Server) handleTelemetry(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, s.buildTelemetryPayload())
}

func (s *Server) handleDockerAction(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id := r.PathValue("id")
	action := r.PathValue("action")
	if err := s.docker.Action(r.Context(), id, action); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{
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

func (s *Server) handleGetKomariSettings(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, s.komari.Status())
}

func (s *Server) handlePostKomariSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var req struct {
		URL    string `json:"url"`
		APIKey string `json:"api_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok":    false,
			"error": "invalid request body",
		})
		return
	}
	if err := s.komari.UpdateOverride(r.Context(), req.URL, req.APIKey); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok":    false,
			"error": err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"status": s.komari.Status(),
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
	raw, err := s.indexTemplate()
	if err != nil || len(raw) == 0 {
		return false
	}

	bootstrapJSON := safeInlineJSON(s.buildBootstrapPayload(r))

	var script bytes.Buffer
	script.WriteString("<script>window.__BOOTSTRAP__=")
	script.Write(bootstrapJSON)
	script.WriteString(";window.__TELEMETRY__=")
	script.Write(safeInlineJSON(s.buildTelemetryPayload()))
	script.WriteString(";</script>")

	out := bytes.Replace(raw, []byte("<!--__INLINE_DATA__-->"), script.Bytes(), 1)

	// Weak ETag over template + bootstrap only. Inline telemetry changes
	// every second, so hashing the full body made 304 unreachable. Telemetry
	// is first-paint seed data: the client refetches /api/telemetry on load,
	// so a 304 serving seconds-old metrics self-corrects within one RTT.
	// Config/template/host changes still change the ETag and force a 200.
	h := sha256.New()
	h.Write(raw)
	h.Write(bootstrapJSON)
	etag := `W/"` + hex.EncodeToString(h.Sum(nil)[:16]) + `"`

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", etag)
	w.Header().Add("Vary", "Accept-Encoding, Cookie")

	if match := r.Header.Get("If-None-Match"); match == "*" ||
		strings.TrimPrefix(match, "W/") == strings.TrimPrefix(etag, "W/") {
		w.WriteHeader(http.StatusNotModified)
		return true
	}

	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		// Gzip cache is keyed by full-body hash (telemetry included), unlike
		// the weak ETag above, so cached bytes are never stale.
		bodySum := sha256.Sum256(out)
		bodyKey := hex.EncodeToString(bodySum[:16])
		s.renderMu.Lock()
		if s.renderETag != bodyKey {
			var buf bytes.Buffer
			gz, _ := gzip.NewWriterLevel(&buf, gzip.DefaultCompression)
			_, _ = gz.Write(out)
			_ = gz.Close()
			s.renderETag = bodyKey
			s.renderGzip = buf.Bytes()
		}
		body := s.renderGzip
		s.renderMu.Unlock()
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(body)
		return true
	}

	_, _ = w.Write(out)
	return true
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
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
