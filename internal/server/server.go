package server

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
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
	startedAt time.Time
}

func New(store *config.Store, h *host.Poller, d *docker.Poller, k *komari.Poller, staticFS fs.FS) *Server {
	return &Server{
		store:     store,
		host:      h,
		docker:    d,
		komari:    k,
		staticFS:  staticFS,
		startedAt: time.Now(),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/bootstrap", s.handleBootstrap)
	mux.HandleFunc("GET /api/telemetry", s.handleTelemetry)
	mux.HandleFunc("GET /api/suggest", s.handleSuggest)
	mux.HandleFunc("GET /api/settings/komari", s.handleGetKomariSettings)
	mux.HandleFunc("POST /api/settings/komari", s.handlePostKomariSettings)

	mux.Handle("/icons/", s.dirHandler("icons", "public, max-age=604800"))
	mux.Handle("/custom-wallpapers/", s.dirHandler("images", "public, max-age=86400"))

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

func (s *Server) renderIndexHTML(w http.ResponseWriter, r *http.Request) bool {
	var raw []byte
	var err error
	if s.staticFS != nil {
		raw, err = fs.ReadFile(s.staticFS, "index.html")
	}
	if err != nil || len(raw) == 0 {
		raw, err = os.ReadFile("frontend/dist/index.html")
		if err != nil {
			return false
		}
	}

	var script bytes.Buffer
	script.WriteString("<script>window.__BOOTSTRAP__=")
	script.Write(safeInlineJSON(s.buildBootstrapPayload(r)))
	script.WriteString(";window.__TELEMETRY__=")
	script.Write(safeInlineJSON(s.buildTelemetryPayload()))
	script.WriteString(";</script>")

	out := bytes.Replace(raw, []byte("<!--__INLINE_DATA__-->"), script.Bytes(), 1)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(out)
	return true
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	cleanPath := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if cleanPath == "" || cleanPath == "." || cleanPath == "index.html" {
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
					w.Header().Set("Cache-Control", "public, max-age=604800")
				}
				http.FileServer(http.FS(s.staticFS)).ServeHTTP(w, r)
				return
			}
		}
	}

	// Fallback to inline-injected index.html for SPA routes.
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
