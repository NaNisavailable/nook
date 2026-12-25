package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	authCookieName    = "nook_auth"
	maxLoginAttempts  = 4096
)

func parseTrustedProxies() []*net.IPNet {
	raw := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES"))
	var cidrs []string
	if raw == "" {
		cidrs = []string{"127.0.0.0/8", "::1/128"}
	} else {
		for _, part := range strings.Split(raw, ",") {
			p := strings.TrimSpace(part)
			if p == "" {
				continue
			}
			if !strings.Contains(p, "/") {
				if ip := net.ParseIP(p); ip != nil {
					if ip.To4() != nil {
						p += "/32"
					} else {
						p += "/128"
					}
				}
			}
			cidrs = append(cidrs, p)
		}
	}
	var out []*net.IPNet
	for _, c := range cidrs {
		if _, n, err := net.ParseCIDR(c); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func (s *Server) isTrustedIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	for _, n := range s.trustedProxies {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func (s *Server) isTrustedProxy(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	return s.isTrustedIP(net.ParseIP(strings.Trim(host, "[]")))
}

// authEnabled reports whether NOOK_AUTH_KEY is configured. When it is not,
// Nook keeps its original no-auth behaviour.
func (s *Server) authEnabled() bool { return s.authKey != "" }

// signAuthExpiry returns "expiryUnix.base64url(hmac)" for the auth cookie.
// Verification is a single local HMAC check: no storage, no I/O.
func (s *Server) signAuthExpiry(exp int64) string {
	payload := strconv.FormatInt(exp, 10)
	mac := hmac.New(sha256.New, []byte(s.authKey))
	mac.Write([]byte("nook-auth-v1." + payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Server) authenticated(r *http.Request) bool {
	if !s.authEnabled() {
		return true
	}
	cookie, err := r.Cookie(authCookieName)
	if err != nil {
		return false
	}
	payload, sig, ok := strings.Cut(cookie.Value, ".")
	if !ok {
		return false
	}
	exp, err := strconv.ParseInt(payload, 10, 64)
	if err != nil || exp <= time.Now().Unix() {
		return false
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(s.authKey))
	mac.Write([]byte("nook-auth-v1." + payload))
	return hmac.Equal(got, mac.Sum(nil))
}

// requireAuth guards APIs and user-content directories. Static bundle assets
// stay public (they contain no user data and the login page needs none of
// them, but they are harmless and cacheable).
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.authenticated(r) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"ok":    false,
			"error": "unauthorized",
		})
	})
}

type loginAttempt struct {
	failures  int
	windowEnd time.Time
}

// loginRateLimited allows 5 failures per IP per 10 minutes.
func (s *Server) loginRateLimited(ip string) bool {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	a := s.loginAttempts[ip]
	if a == nil || time.Now().After(a.windowEnd) {
		return false
	}
	return a.failures >= 5
}

func (s *Server) loginFailed(ip string) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	now := time.Now()
	if len(s.loginAttempts) >= maxLoginAttempts {
		for k, a := range s.loginAttempts {
			if now.After(a.windowEnd) {
				delete(s.loginAttempts, k)
			}
		}
		// If still full, evict one arbitrary entry to cap memory.
		if len(s.loginAttempts) >= maxLoginAttempts {
			for k := range s.loginAttempts {
				delete(s.loginAttempts, k)
				break
			}
		}
	}
	a := s.loginAttempts[ip]
	if a == nil || now.After(a.windowEnd) {
		a = &loginAttempt{windowEnd: now.Add(10 * time.Minute)}
		s.loginAttempts[ip] = a
	}
	a.failures++
}

func (s *Server) loginSucceeded(ip string) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	delete(s.loginAttempts, ip)
}

func (s *Server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	// Trust forwarded headers only when the peer matches TRUSTED_PROXIES
	// (defaults to loopback only). Walk X-Forwarded-For right-to-left and stop
	// at the first IP outside trustedProxies so spoofed headers cannot bypass
	// login rate limiting.
	if s.isTrustedProxy(r.RemoteAddr) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			var fallback string
			for i := len(parts) - 1; i >= 0; i-- {
				cand := strings.TrimSpace(parts[i])
				pip := net.ParseIP(cand)
				if pip == nil {
					continue
				}
				if fallback == "" {
					fallback = cand
				}
				if !s.isTrustedIP(pip) {
					return cand
				}
			}
			if fallback != "" {
				return fallback
			}
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); net.ParseIP(xri) != nil {
			return xri
		}
	}
	return host
}

func (s *Server) isSecureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return s.isTrustedProxy(r.RemoteAddr) && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !s.authEnabled() {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	ip := s.clientIP(r)
	if s.loginRateLimited(ip) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"ok":    false,
			"error": "尝试次数过多，请稍后再试",
		})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var req struct {
		Key  string `json:"key"`
		Days int    `json:"days"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "请求无效"})
		return
	}
	// Constant-time comparison over hashes so length does not leak either.
	got := sha256.Sum256([]byte(req.Key))
	want := sha256.Sum256([]byte(s.authKey))
	if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
		s.loginFailed(ip)
		t := time.NewTimer(300 * time.Millisecond)
		select {
		case <-t.C:
		case <-r.Context().Done():
			t.Stop()
		}
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"ok":    false,
			"error": "Key 不正确",
		})
		return
	}
	s.loginSucceeded(ip)

	var maxAge int
	switch req.Days {
	case 1, 7, 30:
		maxAge = req.Days * 24 * 60 * 60
	case 0: // 永久: browsers cap cookie lifetime; use 10 years.
		maxAge = 10 * 365 * 24 * 60 * 60
	default:
		maxAge = 7 * 24 * 60 * 60
	}
	exp := time.Now().Add(time.Duration(maxAge) * time.Second).Unix()
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    s.signAuthExpiry(exp),
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.isSecureRequest(r),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.isSecureRequest(r),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// loginPageHTML is a self-contained page (no bundle, no API calls, no
// polling) served instead of the app when auth is on and the cookie is
// missing/invalid. It contains no user data.
const loginPageHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0, viewport-fit=cover">
<title>Nook</title>
<link rel="icon" type="image/png" href="/favicon.png">
<style>
:root{color-scheme:light dark;--bg:#f4f1ea;--surface:#fffdf8;--ink:#1a1918;--ink2:#6b675f;--border:#e3ded2;--accent:#1a1918;--on-accent:#fffdf8;--err:#c0392b}
@media(prefers-color-scheme:dark){:root{--bg:#16151a;--surface:#201f26;--ink:#ece7e1;--ink2:#a39e94;--border:#33313c;--accent:#ece7e1;--on-accent:#16151a;--err:#ff7a6b}}
*{box-sizing:border-box}
body{margin:0;min-height:100dvh;display:grid;place-items:center;background:var(--bg);color:var(--ink);font-family:-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif;padding:1rem}
.card{width:min(340px,100%);background:var(--surface);border:1px solid var(--border);border-radius:20px;padding:1.75rem 1.5rem;box-shadow:0 12px 40px rgba(0,0,0,.08)}
.brand{display:flex;align-items:center;gap:.55rem;font-weight:650;font-size:1.05rem}
.brand img{width:26px;height:26px;border-radius:7px}
.sub{color:var(--ink2);font-size:.85rem;margin:.45rem 0 1.25rem}
label{display:block;font-size:.78rem;color:var(--ink2);margin:0 0 .4rem}
input,select{width:100%;padding:.65rem .8rem;border:1px solid var(--border);border-radius:12px;background:transparent;color:var(--ink);font-size:.95rem;outline:none}
input:focus,select:focus{border-color:var(--ink2)}
.row{margin-bottom:1rem}
button{width:100%;padding:.7rem;border:0;border-radius:999px;background:var(--accent);color:var(--on-accent);font-size:.95rem;font-weight:600;cursor:pointer}
button:disabled{opacity:.55;cursor:default}
.err{display:none;color:var(--err);font-size:.83rem;margin:0 0 .8rem}
</style>
</head>
<body>
<form class="card" id="f">
<div class="brand"><img src="/nook-logo.webp" alt="">Nook</div>
<p class="sub">输入访问 Key 后进入</p>
<p class="err" id="err" role="alert"></p>
<div class="row"><label for="key">访问 Key</label><input id="key" type="password" autocomplete="current-password" autofocus required></div>
<div class="row"><label for="days">保持登录</label>
<select id="days">
<option value="1">1 天</option>
<option value="7" selected>7 天</option>
<option value="30">30 天</option>
<option value="0">永久</option>
</select></div>
<button id="btn" type="submit">进入</button>
</form>
<script>
var f=document.getElementById('f'),err=document.getElementById('err'),btn=document.getElementById('btn');
f.addEventListener('submit',function(e){
e.preventDefault();btn.disabled=true;err.style.display='none';
fetch('/api/auth/login',{method:'POST',headers:{'Content-Type':'application/json','X-Requested-With':'nook'},body:JSON.stringify({key:document.getElementById('key').value,days:Number(document.getElementById('days').value)})})
.then(function(r){return r.json().then(function(d){return{ok:r.ok,d:d}})})
.then(function(x){if(x.ok&&x.d.ok){location.reload()}else{throw new Error(x.d.error||'验证失败')}})
.catch(function(e){err.textContent=e.message;err.style.display='block';btn.disabled=false});
});
</script>
</body>
</html>`

func (s *Server) serveLoginPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(loginPageHTML))
}
