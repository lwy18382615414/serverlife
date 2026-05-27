package api

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"serverlite/internal/auth"
	"serverlite/internal/sshctx"
)

const sessionCookieName = "serverlite_session"
const csrfCookieName = "serverlite_csrf"
const csrfHeaderName = "X-CSRF-Token"

// CookieSecure 控制 session/CSRF cookie 是否带 Secure 属性。
// 生产默认 true；本地 HTTP 调试时由 main.go 显式置为 false，避免浏览器丢弃 cookie。
var CookieSecure = true

type tokenSource int

const (
	tokenSourceNone tokenSource = iota
	tokenSourceCookie
	tokenSourceBearer
)

// RequireAuth 要求请求携带有效会话；将 *ssh.Client（远程模式）与主机标识注入 ctx。
func RequireAuth(sessions *auth.SessionManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, source := extractSessionToken(r)
			if token == "" {
				WriteError(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "请先登录", nil)
				return
			}
			session, ok := sessions.GetSession(token)
			if !ok {
				WriteError(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "请先登录", nil)
				return
			}
			if source == tokenSourceCookie && requiresCSRF(r.Method) && !validCSRF(r, session.CSRFToken) {
				WriteError(w, r, http.StatusForbidden, "CSRF_REQUIRED", "缺少或无效的 CSRF token", nil)
				return
			}
			ctx := withAuthSubject(r.Context(), AuthSubject{Session: session})
			ctx = sshctx.WithHostInfo(ctx, session.HostInfo)
			if !session.IsLocal && session.SSHClient != nil {
				ctx = sshctx.WithClient(ctx, session.SSHClient)
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func extractSessionToken(r *http.Request) (string, tokenSource) {
	const bearerPrefix = "bearer "
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(header) > len(bearerPrefix) && strings.EqualFold(header[:len(bearerPrefix)], bearerPrefix) {
		return strings.TrimSpace(header[len(bearerPrefix):]), tokenSourceBearer
	}
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		return strings.TrimSpace(cookie.Value), tokenSourceCookie
	}
	return "", tokenSourceNone
}

func setSessionCookie(w http.ResponseWriter, token string, maxAge int, expires string) {
	setCookie(w, sessionCookieName, token, maxAge, expires, true)
}

func setCSRFCookie(w http.ResponseWriter, token string, maxAge int, expires string) {
	setCookie(w, csrfCookieName, token, maxAge, expires, false)
}

func setCookie(w http.ResponseWriter, name string, value string, maxAge int, expires string, httpOnly bool) {
	cookie := &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: httpOnly,
		Secure:   CookieSecure,
		SameSite: http.SameSiteStrictMode,
	}
	if expires != "" {
		if parsed, err := http.ParseTime(expires); err == nil {
			cookie.Expires = parsed
		}
	}
	http.SetCookie(w, cookie)
}

func requiresCSRF(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return false
	default:
		return true
	}
}

func validCSRF(r *http.Request, expected string) bool {
	expected = strings.TrimSpace(expected)
	if expected == "" {
		return false
	}
	cookie, err := r.Cookie(csrfCookieName)
	if err != nil {
		return false
	}
	cookieValue := strings.TrimSpace(cookie.Value)
	headerValue := strings.TrimSpace(r.Header.Get(csrfHeaderName))
	if cookieValue == "" || headerValue == "" {
		return false
	}
	if len(cookieValue) != len(expected) || len(headerValue) != len(expected) {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(cookieValue), []byte(expected)) != 1 {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(headerValue), []byte(expected)) != 1 {
		return false
	}
	return true
}
