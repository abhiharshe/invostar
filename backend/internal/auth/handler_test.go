package auth_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/invostar/invostar/internal/auth"
	"github.com/invostar/invostar/pkg/jwt"
)

func TestAuthEndpoints(t *testing.T) {
	jwtMgr := jwt.New(jwt.Config{
		Secret:    "test-secret-at-least-32-characters-long!",
		AccessTTL: 15 * time.Minute,
	})

	handler := auth.NewHandler(nil, nil, jwtMgr)
	router := handler.Routes()

	// 1. Test Login with Demo Admin
	loginBody, _ := json.Marshal(map[string]string{
		"email":    "admin@invostar.local",
		"password": "Invostar@2026",
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/login", bytes.NewReader(loginBody))
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on admin login, got %d. Body: %s", rec.Code, rec.Body.String())
	}

	var loginResp struct {
		Success bool `json:"success"`
		Data    struct {
			Tokens struct {
				AccessToken string `json:"access_token"`
			} `json:"tokens"`
		} `json:"data"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&loginResp); err != nil {
		t.Fatalf("failed to decode login response: %v", err)
	}

	accessToken := loginResp.Data.Tokens.AccessToken
	if accessToken == "" {
		t.Fatalf("expected non-empty access token")
	}

	// 2. Test /me Endpoint with Bearer Token
	recMe := httptest.NewRecorder()
	reqMe := httptest.NewRequest("GET", "/me", nil)
	reqMe.Header.Set("Authorization", "Bearer "+accessToken)
	router.ServeHTTP(recMe, reqMe)

	if recMe.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on /me, got %d", recMe.Code)
	}

	// 3. Test Invalid Credentials
	badLogin, _ := json.Marshal(map[string]string{
		"email":    "admin@invostar.local",
		"password": "WrongPassword!",
	})
	recBad := httptest.NewRecorder()
	reqBad := httptest.NewRequest("POST", "/login", bytes.NewReader(badLogin))
	router.ServeHTTP(recBad, reqBad)

	if recBad.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized, got %d", recBad.Code)
	}
}

