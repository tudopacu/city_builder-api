package routing

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInventoryGrantEndpointIsRemoved(t *testing.T) {
	t.Setenv("GAME_URL", "https://game.example.com")
	t.Setenv("SITE_URL", "https://example.com")
	router := newRouter()
	request := httptest.NewRequest(http.MethodPost, "/game/add_inventory_item",
		strings.NewReader(`{"inventory_id":10,"item_id":7,"quantity":100}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("inventory grant endpoint returned %d, want 404", response.Code)
	}
}
