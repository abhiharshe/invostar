package jwt_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/jwt"
)

func TestJWTGenerationAndValidation(t *testing.T) {
	mgr := jwt.New(jwt.Config{
		Secret:        "test-super-secret-jwt-key-min-32-chars-long!",
		RefreshSecret: "test-super-secret-refresh-key-min-32-chars!",
		Issuer:        "test-invostar",
		Audience:      "test-clients",
		AccessTTL:     5 * time.Minute,
		RefreshTTL:    24 * time.Hour,
	})

	orgID := uuid.New()
	userID := uuid.New()
	sessionID := uuid.New()

	claims := jwt.Claims{
		OrganizationID: orgID,
		UserID:         userID,
		Email:          "cashier@invostar.local",
		IsSuperadmin:   false,
		Roles:          []string{"Cashier"},
		Permissions:    []string{"pos:cart:view", "pos:cart:discount"},
		SessionID:      sessionID,
	}

	pair, err := mgr.GenerateTokens(claims)
	if err != nil {
		t.Fatalf("failed to generate token pair: %v", err)
	}

	if pair.AccessToken == "" || pair.RefreshToken == "" {
		t.Fatalf("expected non-empty access and refresh tokens")
	}

	validated, err := mgr.ValidateAccessToken(pair.AccessToken)
	if err != nil {
		t.Fatalf("failed to validate access token: %v", err)
	}

	if validated.OrganizationID != orgID {
		t.Errorf("expected orgID %s, got %s", orgID, validated.OrganizationID)
	}
	if validated.UserID != userID {
		t.Errorf("expected userID %s, got %s", userID, validated.UserID)
	}
	if validated.Email != "cashier@invostar.local" {
		t.Errorf("expected email cashier@invostar.local, got %s", validated.Email)
	}
	if len(validated.Permissions) != 2 {
		t.Errorf("expected 2 permissions, got %d", len(validated.Permissions))
	}
}

func TestExpiredToken(t *testing.T) {
	mgr := jwt.New(jwt.Config{
		Secret:        "test-super-secret-jwt-key-min-32-chars-long!",
		RefreshSecret: "test-super-secret-refresh-key-min-32-chars!",
		AccessTTL:     -1 * time.Second, // Already expired
	})

	claims := jwt.Claims{
		OrganizationID: uuid.New(),
		UserID:         uuid.New(),
		SessionID:      uuid.New(),
	}

	pair, err := mgr.GenerateTokens(claims)
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}

	_, err = mgr.ValidateAccessToken(pair.AccessToken)
	if err != jwt.ErrExpiredToken {
		t.Errorf("expected ErrExpiredToken, got %v", err)
	}
}

