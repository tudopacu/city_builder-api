package services

import (
	"API/api/dto"
	"API/api/dto/requests"
	"API/api/dto/responses"
	"API/authentication"
	"API/database"
	"API/models"
	"fmt"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"
)

func Register(request requests.PlayerRegistrationRequest) (int, responses.PlayerRegistrationResponse) {
	request.Username = strings.TrimSpace(request.Username)
	if request.Username == "" || request.Password == "" || request.Email == "" {
		return http.StatusBadRequest, responses.PlayerRegistrationResponse{Error: "Invalid request"}
	}

	_, err := mail.ParseAddress(request.Email)

	if err != nil {
		return http.StatusBadRequest, responses.PlayerRegistrationResponse{Error: "Invalid email format"}
	}

	if !request.AcceptedTerms {
		return http.StatusBadRequest, responses.PlayerRegistrationResponse{Error: "Agree to the Terms of Service and acknowledge the Privacy Policy to register"}
	}

	pwHash, err := bcrypt.GenerateFromPassword([]byte(request.Password), bcrypt.DefaultCost)
	if err != nil {
		return http.StatusInternalServerError, responses.PlayerRegistrationResponse{Error: "Internal error"}
	}

	player := &models.Player{
		Username: request.Username,
		Password: string(pwHash),
		Email:    request.Email,
	}

	if err := database.DB.Create(player).Error; err != nil {
		if strings.Contains(err.Error(), "Duplicate") {
			return http.StatusConflict, responses.PlayerRegistrationResponse{Error: "Player already exists"}
		}
		return http.StatusInternalServerError, responses.PlayerRegistrationResponse{Error: "Failed to create player"}
	}

	return http.StatusOK, responses.PlayerRegistrationResponse{Player: &dto.Player{Id: player.ID, Username: player.Username}}
}

// timingDummyHash is compared against when a username does not exist. Without it the
// response would return sooner for unknown usernames, and timing would reveal which
// usernames exist. It uses the cost of real password hashes.
var timingDummyHash = sync.OnceValue(func() []byte {
	hash, err := bcrypt.GenerateFromPassword([]byte("timing-equalizer"), bcrypt.DefaultCost)
	if err != nil {
		return nil
	}
	return hash
})

func Login(request requests.PlayerLoginRequest) (int, responses.PlayerLoginResponse, *http.Cookie) {
	var player models.Player

	if err := database.DB.Where("username = ?", request.Username).First(&player).Error; err != nil {
		_ = bcrypt.CompareHashAndPassword(timingDummyHash(), []byte(request.Password))
		return http.StatusUnauthorized, responses.PlayerLoginResponse{Error: "Invalid credentials"}, nil
	}

	if err := bcrypt.CompareHashAndPassword([]byte(player.Password), []byte(request.Password)); err != nil {
		return http.StatusUnauthorized, responses.PlayerLoginResponse{Error: "Invalid credentials"}, nil
	}

	tokenID, err := authentication.NewTokenID()
	if err != nil {
		return http.StatusInternalServerError, responses.PlayerLoginResponse{Error: "Failed to create token"}, nil
	}

	expiresAt := time.Now().Add(24 * time.Hour)
	claims := jwt.RegisteredClaims{
		ID:        tokenID,
		Subject:   fmt.Sprintf("%d", player.ID),
		ExpiresAt: jwt.NewNumericDate(expiresAt),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(authentication.JwtSecret)
	if err != nil {
		return http.StatusInternalServerError, responses.PlayerLoginResponse{Error: "Failed to create token"}, nil
	}

	return http.StatusOK, responses.PlayerLoginResponse{Player: &dto.Player{Id: player.ID, Username: player.Username}}, authentication.SessionCookie(signed, expiresAt)
}

func PlayerByID(playerID uint) (int, responses.PlayerByCookieResponse) {
	var player models.Player
	if err := database.DB.First(&player, playerID).Error; err != nil {
		return http.StatusNotFound, responses.PlayerByCookieResponse{Error: "Player not found"}
	}

	return http.StatusOK, responses.PlayerByCookieResponse{Player: &dto.Player{Id: player.ID, Username: player.Username}}
}
