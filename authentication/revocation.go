package authentication

import (
	"context"
	"fmt"
	"time"

	redisClient "API/redis"
)

const revokedTokenKeyPrefix = "auth:revoked_token:"

func revokedTokenKey(tokenID string) string {
	return revokedTokenKeyPrefix + tokenID
}

// RevokeToken makes AuthMiddleware reject the token until it would have expired. A token
// that does not verify cannot be used anyway, and a token without an ID cannot be
// matched later, so neither needs an entry and both return nil.
func RevokeToken(ctx context.Context, token string) error {
	claims, err := parseSessionToken(token)
	if err != nil {
		return nil
	}
	tokenID, _ := claims["jti"].(string)
	if tokenID == "" {
		return nil
	}
	expiry, err := claims.GetExpirationTime()
	if err != nil || expiry == nil {
		return nil
	}
	remaining := time.Until(expiry.Time)
	if remaining <= 0 {
		return nil
	}
	if err := redisClient.RDB.Set(ctx, revokedTokenKey(tokenID), "1", remaining).Err(); err != nil {
		return fmt.Errorf("revoke session token: %w", err)
	}
	return nil
}

// isTokenRevoked reports whether logout revoked the token. A failed lookup is returned
// as an error, never as "not revoked", so the caller can refuse the request.
func isTokenRevoked(ctx context.Context, tokenID string) (bool, error) {
	count, err := redisClient.RDB.Exists(ctx, revokedTokenKey(tokenID)).Result()
	if err != nil {
		return false, fmt.Errorf("check revoked session token: %w", err)
	}
	return count > 0, nil
}
