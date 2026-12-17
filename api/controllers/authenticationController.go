package controllers

import (
	"API/api/dto/requests"
	"API/api/services"
	"API/authentication"
	"github.com/gin-gonic/gin"
	"net/http"
)

func HandleRegister(c *gin.Context) {
	var request requests.PlayerRegistrationRequest

	if err := c.BindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	var statusCode, response = services.Register(request)

	c.JSON(statusCode, response)
}

func HandleLogin(c *gin.Context) {
	var request requests.PlayerLoginRequest
	if err := c.BindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}

	var statusCode, response, cookie = services.LoginWithThrottle(c.Request.Context(), request)

	if cookie != nil {
		http.SetCookie(c.Writer, cookie)
	}

	c.JSON(statusCode, response)
}

// HandleLogout revokes the session token on the server, so a copy of it stops working,
// and clears the cookie in the browser. If the revocation cannot be stored, the cookie
// is kept so the player can retry, and the token stays valid until then.
func HandleLogout(c *gin.Context) {
	if token := authentication.TokenFromRequest(c.Request); token != "" {
		if err := authentication.RevokeToken(c.Request.Context(), token); err != nil {
			_ = c.Error(err)
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "logout failed, try again"})
			return
		}
	}
	http.SetCookie(c.Writer, authentication.ExpiredSessionCookie())
	c.JSON(http.StatusOK, gin.H{"message": "logged out"})
}

// requirePlayerID returns the player that AuthMiddleware authenticated. Handlers
// must take the player from here, never from the request. When there is no
// player it has already responded with 401, so the handler only has to return.
func requirePlayerID(c *gin.Context) (uint, bool) {
	playerID, ok := authentication.PlayerID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthenticated"})
	}
	return playerID, ok
}

func GetPlayer(c *gin.Context) {
	playerID, ok := requirePlayerID(c)
	if !ok {
		return
	}

	var statusCode, response = services.PlayerByID(playerID)

	c.JSON(statusCode, response)
}
