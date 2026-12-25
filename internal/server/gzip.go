package server

import (
	"compress/gzip"
	"io"
	"net/http"
	"path"
	"strings"
	"sync"
)

var gzipPool = sync.Pool{
	New: func() any {
		w, _ := gzip.NewWriterLevel(io.Discard, gzip.DefaultCompression)
		return w
	},
}

type gzipResponseWriter struct {
	gz      *gzip.Writer
	status  int
	wrote   bool
	gzipped bool
	http.ResponseWriter
}

func (g *gzipResponseWriter) WriteHeader(code int) {
	g.status = code
	if code == http.StatusNotModified || code == http.StatusNoContent || code == http.StatusPartialContent {
		// Bodyless and partial responses must not carry a gzip body.
		g.wrote = true
		g.ResponseWriter.WriteHeader(code)
	}
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	if !g.wrote {
		g.wrote = true
		if g.Header().Get("Content-Encoding") != "" || g.status == http.StatusPartialContent {
			// Handler already encoded the body or sent a partial range.
			if g.status != 0 {
				g.ResponseWriter.WriteHeader(g.status)
			}
			return g.ResponseWriter.Write(b)
		}
		g.gzipped = true
		g.Header().Del("Content-Length")
		g.Header().Set("Content-Encoding", "gzip")
		if g.status != 0 {
			g.ResponseWriter.WriteHeader(g.status)
		}
	}
	if !g.gzipped {
		return g.ResponseWriter.Write(b)
	}
	return g.gz.Write(b)
}

func shouldSkipGzip(urlPath string) bool {
	switch strings.ToLower(path.Ext(urlPath)) {
	case ".webp", ".png", ".jpg", ".jpeg", ".gif", ".ico", ".avif", ".mp4", ".webm", ".mp3", ".pdf", ".woff2", ".woff", ".zip", ".gz":
		return true
	default:
		return false
	}
}

func gzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead ||
			r.Header.Get("Range") != "" ||
			!strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") ||
			shouldSkipGzip(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		gz := gzipPool.Get().(*gzip.Writer)
		gz.Reset(w)
		grw := &gzipResponseWriter{gz: gz, ResponseWriter: w}
		defer func() {
			if !grw.wrote && grw.status != 0 {
				grw.ResponseWriter.WriteHeader(grw.status)
			}
			if grw.gzipped {
				_ = gz.Close()
			}
			gzipPool.Put(gz)
		}()

		w.Header().Add("Vary", "Accept-Encoding")
		next.ServeHTTP(grw, r)
	})
}
