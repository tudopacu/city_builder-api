package authentication

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	sessionCookieName = "auth_token"
	sessionLifetime   = 24 * time.Hour
)

// TokenFromRequest returns the session token a request carries. The cookie wins over
// the Authorization header.
func TokenFromRequest(r *http.Request) string {
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		return cookie.Value
	}
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimPrefix(auth, "Bearer ")
	}
	return ""
}

// NewTokenID returns a random identifier for a new session token. It goes in the jti
// claim, so logout can revoke exactly that token.
func NewTokenID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate token id: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

// SessionCookie builds the auth_token cookie that carries a session token.
func SessionCookie(token string, expires time.Time) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(sessionLifetime / time.Second),
		HttpOnly: true,
		Secure:   CookieSecure(),
		SameSite: http.SameSiteLaxMode,
	}
}

// ExpiredSessionCookie clears the auth_token cookie in the browser.
func ExpiredSessionCookie() *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   CookieSecure(),
		SameSite: http.SameSiteLaxMode,
	}
}

// CookieSecure reports whether session cookies carry the Secure attribute. It is opt-in
// through AUTH_COOKIE_SECURE=true. Keep it off while the apps are served over plain
// HTTP: browsers drop Secure cookies there, and login would stop working.
func CookieSecure() bool {
	return os.Getenv("AUTH_COOKIE_SECURE") == "true"
}
