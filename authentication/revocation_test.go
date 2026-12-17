package authentication

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	redisClient "API/redis"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
)

// revocationTestRedis substitutes only the Redis boundary. It records SET and EXISTS,
// keeps the requested expiry, and can fail every command to simulate an outage.
type revocationTestRedis struct {
	mu     sync.Mutex
	values map[string]string
	ttls   map[string]time.Duration
	err    error
}

func newRevocationTestRedis(t *testing.T) *revocationTestRedis {
	t.Helper()
	fake := &revocationTestRedis{values: make(map[string]string), ttls: make(map[string]time.Duration)}
	// An IP avoids DNS during the client's endpoint detection, before hooks run.
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379"})
	client.AddHook(fake)
	previous := redisClient.RDB
	redisClient.RDB = client
	t.Cleanup(func() {
		redisClient.RDB = previous
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})
	return fake
}

func (f *revocationTestRedis) setErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

func (f *revocationTestRedis) stored() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.values)
}

func (f *revocationTestRedis) ttl(key string) time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ttls[key]
}

func (f *revocationTestRedis) DialHook(redis.DialHook) redis.DialHook {
	return func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("revocation test must not open network connections")
	}
}

func (f *revocationTestRedis) ProcessHook(redis.ProcessHook) redis.ProcessHook {
	return func(_ context.Context, cmd redis.Cmder) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.err != nil {
			cmd.SetErr(f.err)
			return f.err
		}
		args := cmd.Args()
		switch cmd.Name() {
		case "set":
			key := args[1].(string)
			f.values[key] = fmt.Sprint(args[2])
			for i := 3; i+1 < len(args); i += 2 {
				amount, err := strconv.ParseInt(fmt.Sprint(args[i+1]), 10, 64)
				if err != nil {
					cmd.SetErr(err)
					return err
				}
				switch strings.ToLower(fmt.Sprint(args[i])) {
				case "px":
					f.ttls[key] = time.Duration(amount) * time.Millisecond
				case "ex":
					f.ttls[key] = time.Duration(amount) * time.Second
				}
			}
			cmd.(*redis.StatusCmd).SetVal("OK")
			return nil
		case "exists":
			var count int64
			for _, arg := range args[1:] {
				if _, ok := f.values[fmt.Sprint(arg)]; ok {
					count++
				}
			}
			cmd.(*redis.IntCmd).SetVal(count)
			return nil
		default:
			err := fmt.Errorf("unsupported revocation test command: %s", cmd.Name())
			cmd.SetErr(err)
			return err
		}
	}
}

func (f *revocationTestRedis) ProcessPipelineHook(redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(context.Context, []redis.Cmder) error {
		return errors.New("revocation test does not support pipelines")
	}
}

func sessionTestToken(t *testing.T, secret []byte, id string, expiresAt time.Time) string {
	t.Helper()
	return signTestToken(t, jwt.SigningMethodHS256, jwt.MapClaims{"sub": "7", "jti": id, "exp": expiresAt.Unix()}, secret)
}

func TestRevokedTokenIsRejectedUntilItExpires(t *testing.T) {
	fake := newRevocationTestRedis(t)
	secret := useTestJwtSecret(t)
	token := sessionTestToken(t, secret, "session-1", time.Now().Add(time.Hour))

	if response := performProtectedRequest(newTestRequest(token)); response.Code != http.StatusOK {
		t.Fatalf("token before revocation = %d %s, want 200", response.Code, response.Body.String())
	}
	if err := RevokeToken(context.Background(), token); err != nil {
		t.Fatal(err)
	}
	bearer := newTestRequest("")
	bearer.Header.Set("Authorization", "Bearer "+token)
	for name, request := range map[string]*http.Request{"cookie": newTestRequest(token), "bearer header": bearer} {
		response := performProtectedRequest(request)
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "invalid token") {
			t.Fatalf("%s after revocation = %d %s, want 401 invalid token", name, response.Code, response.Body.String())
		}
	}
	// The entry lives only as long as the token could still be used.
	if ttl := fake.ttl(revokedTokenKey("session-1")); ttl <= 0 || ttl > time.Hour {
		t.Fatalf("revocation TTL = %v, want within the token lifetime", ttl)
	}
}

func TestRevokeTokenStoresNothingForTokensItCannotMatch(t *testing.T) {
	fake := newRevocationTestRedis(t)
	secret := useTestJwtSecret(t)
	future := time.Now().Add(time.Hour)
	for name, token := range map[string]string{
		"expired":      sessionTestToken(t, secret, "old", time.Now().Add(-time.Hour)),
		"no token ID":  signTestToken(t, jwt.SigningMethodHS256, jwt.MapClaims{"sub": "7", "exp": future.Unix()}, secret),
		"forged":       sessionTestToken(t, []byte("a-different-secret-0123456789abcdef"), "forged", future),
		"malformed":    "not-a-token",
		"empty string": "",
	} {
		t.Run(name, func(t *testing.T) {
			if err := RevokeToken(context.Background(), token); err != nil {
				t.Fatalf("RevokeToken = %v, want nil", err)
			}
		})
	}
	if n := fake.stored(); n != 0 {
		t.Fatalf("stored %d revocation entries for tokens that cannot be matched", n)
	}
}

func TestRevokeTokenReportsStorageFailure(t *testing.T) {
	fake := newRevocationTestRedis(t)
	secret := useTestJwtSecret(t)
	token := sessionTestToken(t, secret, "session-2", time.Now().Add(time.Hour))
	fake.setErr(errors.New("connection refused"))
	if err := RevokeToken(context.Background(), token); err == nil {
		t.Fatal("RevokeToken returned nil although the revocation was not stored")
	}
}

// If the revocation list cannot be read, a logged-out token must not be accepted.
func TestAuthMiddlewareFailsClosedWhenRevocationCheckFails(t *testing.T) {
	fake := newRevocationTestRedis(t)
	secret := useTestJwtSecret(t)
	token := sessionTestToken(t, secret, "session-3", time.Now().Add(time.Hour))
	fake.setErr(errors.New("connection refused"))

	response := performProtectedRequest(newTestRequest(token))
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "authentication is temporarily unavailable") {
		t.Fatalf("response = %d %s, want 503", response.Code, response.Body.String())
	}
}
