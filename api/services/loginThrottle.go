package services

import (
	"API/api/dto/requests"
	"API/api/dto/responses"
	redisClient "API/redis"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"net/http"
	"strings"
	"time"
)

const (
	// loginAttemptWindow is how long attempts are counted. The window starts with the
	// first attempt and is never extended, so a locked username unlocks on schedule.
	loginAttemptWindow = 15 * time.Minute
	// maxLoginAttempts is how many attempts one username gets per window. A successful
	// login clears the count.
	maxLoginAttempts = 10
)

// loginAttemptsKey hashes the normalized username. Every spelling of one account shares
// a counter, and an oversized username cannot make the key arbitrarily long.
func loginAttemptsKey(username string) string {
	normalized := strings.ToLower(strings.TrimSpace(username))
	sum := sha256.Sum256([]byte(normalized))
	return "auth:login_attempts:" + hex.EncodeToString(sum[:])
}

// LoginWithThrottle runs Login behind a per-username attempt limit. Every attempt is
// counted, including attempts for usernames that do not exist, so the limit says nothing
// about which usernames exist. If the counter cannot be read or written, the login is
// refused rather than run without the limit.
func LoginWithThrottle(ctx context.Context, request requests.PlayerLoginRequest) (int, responses.PlayerLoginResponse, *http.Cookie) {
	key := loginAttemptsKey(request.Username)
	rdb := redisClient.RDB

	attempts, err := rdb.Incr(ctx, key).Result()
	if err == nil {
		err = rdb.ExpireNX(ctx, key, loginAttemptWindow).Err()
	}
	if err != nil {
		log.Printf("login attempt limit unavailable: %v", err)
		return http.StatusServiceUnavailable, responses.PlayerLoginResponse{Error: "Login is temporarily unavailable"}, nil
	}
	if attempts > maxLoginAttempts {
		return http.StatusTooManyRequests, responses.PlayerLoginResponse{Error: "Too many login attempts. Try again later."}, nil
	}

	status, response, cookie := Login(request)
	if status == http.StatusOK {
		if err := rdb.Del(ctx, key).Err(); err != nil {
			// The counter expires on its own, so a failed reset only delays the next lockout.
			log.Printf("reset login attempts: %v", err)
		}
	}
	return status, response, cookie
}
