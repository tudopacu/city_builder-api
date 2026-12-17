package authentication

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

type Server struct {
}

type contextKey string

const playerIDKey contextKey = "player_id"

// PlayerID returns the ID of the player that AuthMiddleware authenticated.
func PlayerID(c *gin.Context) (uint, bool) {
	value, ok := c.Get(playerIDKey)
	if !ok {
		return 0, false
	}
	id, ok := value.(uint)
	return id, ok
}

var errInvalidToken = errors.New("invalid token")

// parseSessionToken verifies the signature, the HS256 algorithm and the expiry of a
// session token, and returns its claims.
func parseSessionToken(tokenStr string) (jwt.MapClaims, error) {
	parsed, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
		// HMAC accepts an empty key, so never verify before InitJwtSecret has run.
		if len(JwtSecret) < minJwtSecretLength {
			return nil, errors.New("jwt secret is not configured")
		}
		return JwtSecret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired())
	if err != nil {
		return nil, err
	}
	if !parsed.Valid {
		return nil, errInvalidToken
	}
	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return nil, errInvalidToken
	}
	return claims, nil
}

func (s *Server) AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenStr := TokenFromRequest(c.Request)
		if tokenStr == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthenticated"})
			c.Abort()
			return
		}

		claims, err := parseSessionToken(tokenStr)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			c.Abort()
			return
		}
		sub, ok := claims["sub"].(string)
		if !ok || sub == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token subject"})
			c.Abort()
			return
		}

		// Unlike Sscanf, ParseUint rejects anything after the digits, so the
		// subject can only ever be a plain player ID.
		id, err := strconv.ParseUint(sub, 10, 32)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid user id in token"})
			c.Abort()
			return
		}

		// Tokens issued before the jti claim existed cannot be revoked, so they are refused.
		tokenID, ok := claims["jti"].(string)
		if !ok || tokenID == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			c.Abort()
			return
		}

		// A failed revocation lookup refuses the request. Treating it as "not revoked"
		// would let a logged-out token work whenever Redis is unavailable.
		revoked, err := isTokenRevoked(c.Request.Context(), tokenID)
		if err != nil {
			log.Printf("session revocation check failed: %v", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "authentication is temporarily unavailable"})
			c.Abort()
			return
		}
		if revoked {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			c.Abort()
			return
		}

		c.Set(playerIDKey, uint(id))

		c.Next()
	}
}
