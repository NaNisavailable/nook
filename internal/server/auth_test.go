package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAuthenticated(t *testing.T) {
	s := &Server{authKey: "secret-key"}

	// No cookie.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if s.authenticated(req) {
		t.Fatal("request without cookie should not authenticate")
	}

	// Valid cookie.
	exp := time.Now().Add(time.Hour).Unix()
	req.AddCookie(&http.Cookie{Name: authCookieName, Value: s.signAuthExpiry(exp)})
	if !s.authenticated(req) {
		t.Fatal("valid cookie should authenticate")
	}

	// Expired cookie.
	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.AddCookie(&http.Cookie{Name: authCookieName, Value: s.signAuthExpiry(time.Now().Add(-time.Hour).Unix())})
	if s.authenticated(req2) {
		t.Fatal("expired cookie should not authenticate")
	}

	// Tampered signature.
	req3 := httptest.NewRequest(http.MethodGet, "/", nil)
	req3.AddCookie(&http.Cookie{Name: authCookieName, Value: s.signAuthExpiry(exp) + "x"})
	if s.authenticated(req3) {
		t.Fatal("tampered cookie should not authenticate")
	}

	// Auth disabled: everything passes (backward compatible).
	open := &Server{}
	if !open.authenticated(httptest.NewRequest(http.MethodGet, "/", nil)) {
		t.Fatal("disabled auth should allow all requests")
	}
}

func TestLoginSetsCookie(t *testing.T) {
	s := &Server{
		authKey:        "secret-key",
		loginAttempts:  map[string]*loginAttempt{},
		trustedProxies: parseTrustedProxies(),
	}
	body := strings.NewReader(`{"key":"secret-key","days":7}`)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", body)
	req.RemoteAddr = "192.168.1.10:1234"
	rec := httptest.NewRecorder()
	s.handleLogin(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200", rec.Code)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != authCookieName || !cookies[0].HttpOnly {
		t.Fatalf("expected one HttpOnly auth cookie, got %+v", cookies)
	}
	if cookies[0].MaxAge != 7*24*60*60 {
		t.Fatalf("cookie MaxAge = %d, want 7 days", cookies[0].MaxAge)
	}
}

func TestLoginRejectsWrongKey(t *testing.T) {
	s := &Server{
		authKey:        "secret-key",
		loginAttempts:  map[string]*loginAttempt{},
		trustedProxies: parseTrustedProxies(),
	}
	body := strings.NewReader(`{"key":"wrong","days":7}`)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", body)
	req.RemoteAddr = "192.168.1.11:1234"
	rec := httptest.NewRecorder()
	s.handleLogin(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("login status = %d, want 401", rec.Code)
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("wrong key must not set a cookie")
	}
}

func TestClientIPForwarded(t *testing.T) {
	// Default (loopback only): untrusted LAN peer cannot spoof X-Real-IP / X-Forwarded-For.
	defaultSrv := &Server{trustedProxies: parseTrustedProxies()}
	reqUntrusted := httptest.NewRequest("POST", "/api/auth/login", nil)
	reqUntrusted.RemoteAddr = "192.168.1.50:1234"
	reqUntrusted.Header.Set("X-Real-IP", "1.2.3.4")
	if got := defaultSrv.clientIP(reqUntrusted); got != "192.168.1.50" {
		t.Errorf("untrusted LAN clientIP = %q, want 192.168.1.50", got)
	}

	// Explicit TRUSTED_PROXIES: trust forwarded headers from that CIDR.
	t.Setenv("TRUSTED_PROXIES", "172.17.0.0/16")
	s := &Server{trustedProxies: parseTrustedProxies()}

	// Walk right-to-left: ignore spoofed leftmost IP and skip private proxy hop.
	req := httptest.NewRequest("POST", "/api/auth/login", nil)
	req.RemoteAddr = "172.17.0.1:1234"
	req.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.9, 172.17.0.1")
	if got := s.clientIP(req); got != "203.0.113.9" {
		t.Errorf("proxied XFF clientIP = %q, want 203.0.113.9", got)
	}

	// X-Forwarded-For takes precedence over spoofable X-Real-IP.
	req.Header.Set("X-Real-IP", "198.51.100.7")
	if got := s.clientIP(req); got != "203.0.113.9" {
		t.Errorf("XFF-over-X-Real-IP clientIP = %q, want 203.0.113.9", got)
	}

	// X-Real-IP is used only when X-Forwarded-For is absent.
	reqXRI := httptest.NewRequest("POST", "/api/auth/login", nil)
	reqXRI.RemoteAddr = "172.17.0.1:1234"
	reqXRI.Header.Set("X-Real-IP", "198.51.100.7")
	if got := s.clientIP(reqXRI); got != "198.51.100.7" {
		t.Errorf("X-Real-IP fallback clientIP = %q, want 198.51.100.7", got)
	}

	// When all XFF entries are private/loopback, fall back to the rightmost valid IP.
	reqAllPriv := httptest.NewRequest("POST", "/api/auth/login", nil)
	reqAllPriv.RemoteAddr = "172.17.0.1:1234"
	reqAllPriv.Header.Set("X-Forwarded-For", "192.168.1.50, 10.0.0.2")
	if got := s.clientIP(reqAllPriv); got != "10.0.0.2" {
		t.Errorf("all-private XFF clientIP = %q, want 10.0.0.2", got)
	}

	// Direct public peer: ignore spoofed forwarded headers.
	req.RemoteAddr = "203.0.113.10:1234"
	if got := s.clientIP(req); got != "203.0.113.10" {
		t.Errorf("direct clientIP = %q, want 203.0.113.10", got)
	}
}

func TestCSRFHeaderRequired(t *testing.T) {
	h := requireCSRFHeader(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/docker/x/stop", nil))
	if rec.Code != http.StatusForbidden {
		t.Errorf("no header: got %d", rec.Code)
	}
	req := httptest.NewRequest("POST", "/api/docker/x/stop", nil)
	req.Header.Set("X-Requested-With", "nook")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Errorf("with header: got %d", rec.Code)
	}
}
