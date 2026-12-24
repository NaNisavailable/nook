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
	s := &Server{authKey: "secret-key"}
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
	s := &Server{authKey: "secret-key"}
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
