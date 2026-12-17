package authentication

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSessionCookieIsSecureOnlyWhenConfigured(t *testing.T) {
	expires := time.Now().Add(time.Hour)

	t.Setenv("AUTH_COOKIE_SECURE", "")
	if SessionCookie("token", expires).Secure || ExpiredSessionCookie().Secure {
		t.Fatal("session cookies are Secure by default, which browsers drop over plain HTTP")
	}

	t.Setenv("AUTH_COOKIE_SECURE", "true")
	if !SessionCookie("token", expires).Secure || !ExpiredSessionCookie().Secure {
		t.Fatal("AUTH_COOKIE_SECURE=true did not make session cookies Secure")
	}
}

func TestTokenFromRequestPrefersCookieOverBearerHeader(t *testing.T) {
	both := httptest.NewRequest(http.MethodGet, "/", nil)
	both.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "from-cookie"})
	both.Header.Set("Authorization", "Bearer from-header")
	if got := TokenFromRequest(both); got != "from-cookie" {
		t.Fatalf("TokenFromRequest = %q, want the cookie", got)
	}

	header := httptest.NewRequest(http.MethodGet, "/", nil)
	header.Header.Set("Authorization", "Bearer from-header")
	if got := TokenFromRequest(header); got != "from-header" {
		t.Fatalf("TokenFromRequest = %q, want the bearer token", got)
	}

	if got := TokenFromRequest(httptest.NewRequest(http.MethodGet, "/", nil)); got != "" {
		t.Fatalf("TokenFromRequest without credentials = %q, want empty", got)
	}
}

func TestNewTokenIDIsRandomHex(t *testing.T) {
	seen := make(map[string]bool)
	for range 100 {
		id, err := NewTokenID()
		if err != nil {
			t.Fatal(err)
		}
		if len(id) != 32 || seen[id] {
			t.Fatalf("token ID %q is not a fresh 32-character value", id)
		}
		seen[id] = true
	}
}
