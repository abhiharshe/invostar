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
			User struct {
				BranchID string `json:"branch_id"`
			} `json:"user"`
			Branch struct {
				ID   string `json:"id"`
				Code string `json:"code"`
			} `json:"branch"`
			Tokens struct {
				AccessToken  string `json:"access_token"`
				RefreshToken string `json:"refresh_token"`
			} `json:"tokens"`
		} `json:"data"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&loginResp); err != nil {
		t.Fatalf("failed to decode login response: %v", err)
	}

	accessToken := loginResp.Data.Tokens.AccessToken
	refreshToken := loginResp.Data.Tokens.RefreshToken
	if accessToken == "" || refreshToken == "" {
		t.Fatalf("expected non-empty access and refresh tokens, got access=%q, refresh=%q", accessToken, refreshToken)
	}
	if loginResp.Data.User.BranchID == "" || loginResp.Data.Branch.ID == "" {
		t.Fatalf("expected branch_id and branch metadata on login response, got %+v", loginResp.Data)
	}

	// 2. Test /me Endpoint with Bearer Token and X-Branch-ID override
	overrideBranch := "22222222-2222-2222-2222-222222222222"
	recMe := httptest.NewRecorder()
	reqMe := httptest.NewRequest("GET", "/me", nil)
	reqMe.Header.Set("Authorization", "Bearer "+accessToken)
	reqMe.Header.Set("X-Branch-ID", overrideBranch)
	router.ServeHTTP(recMe, reqMe)

	if recMe.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on /me, got %d", recMe.Code)
	}

	var meResp struct {
		Success bool `json:"success"`
		Data    struct {
			BranchID string `json:"branch_id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(recMe.Body).Decode(&meResp); err != nil {
		t.Fatalf("failed to decode /me response: %v", err)
	}
	if meResp.Data.BranchID != overrideBranch {
		t.Errorf("expected /me branch_id=%s from X-Branch-ID, got %s", overrideBranch, meResp.Data.BranchID)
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

	// 4. Test Token Refresh - Success
	refreshBody, _ := json.Marshal(map[string]string{
		"refresh_token": refreshToken,
	})
	recRefresh := httptest.NewRecorder()
	reqRefresh := httptest.NewRequest("POST", "/refresh", bytes.NewReader(refreshBody))
	router.ServeHTTP(recRefresh, reqRefresh)

	if recRefresh.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on token refresh, got %d. Body: %s", recRefresh.Code, recRefresh.Body.String())
	}

	var refreshResp struct {
		Success bool `json:"success"`
		Data    struct {
			Tokens struct {
				AccessToken  string `json:"access_token"`
				RefreshToken string `json:"refresh_token"`
			} `json:"tokens"`
		} `json:"data"`
	}
	if err := json.NewDecoder(recRefresh.Body).Decode(&refreshResp); err != nil {
		t.Fatalf("failed to decode refresh response: %v", err)
	}
	if refreshResp.Data.Tokens.AccessToken == "" || refreshResp.Data.Tokens.RefreshToken == "" {
		t.Errorf("expected non-empty refreshed token pair")
	}

	// 5. Test Token Refresh - Invalid Token
	badRefreshBody, _ := json.Marshal(map[string]string{
		"refresh_token": "totally.bogus.token",
	})
	recBadRefresh := httptest.NewRecorder()
	reqBadRefresh := httptest.NewRequest("POST", "/refresh", bytes.NewReader(badRefreshBody))
	router.ServeHTTP(recBadRefresh, reqBadRefresh)

	if recBadRefresh.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized on invalid refresh token, got %d", recBadRefresh.Code)
	}

	// 6. Test Token Refresh - Missing Token
	emptyRefreshBody, _ := json.Marshal(map[string]string{})
	recEmptyRefresh := httptest.NewRecorder()
	reqEmptyRefresh := httptest.NewRequest("POST", "/refresh", bytes.NewReader(emptyRefreshBody))
	router.ServeHTTP(recEmptyRefresh, reqEmptyRefresh)

	if recEmptyRefresh.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request on missing refresh token, got %d", recEmptyRefresh.Code)
	}

	// 7. Test Update Profile - Success
	updateProfileBody, _ := json.Marshal(map[string]string{
		"full_name": "Master SuperAdmin Chief",
		"email":     "chief.admin@invostar.local",
	})
	recProfile := httptest.NewRecorder()
	reqProfile := httptest.NewRequest("PUT", "/profile", bytes.NewReader(updateProfileBody))
	reqProfile.Header.Set("Authorization", "Bearer "+accessToken)
	router.ServeHTTP(recProfile, reqProfile)

	if recProfile.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on update profile, got %d. Body: %s", recProfile.Code, recProfile.Body.String())
	}

	var profileResp struct {
		Success bool `json:"success"`
		Data    struct {
			FullName string `json:"full_name"`
			Email    string `json:"email"`
		} `json:"data"`
	}
	if err := json.NewDecoder(recProfile.Body).Decode(&profileResp); err != nil {
		t.Fatalf("failed to decode profile response: %v", err)
	}
	if profileResp.Data.FullName != "Master SuperAdmin Chief" || profileResp.Data.Email != "chief.admin@invostar.local" {
		t.Errorf("unexpected profile update response: %+v", profileResp.Data)
	}

	// 8. Test Change Password - Wrong Current Password
	wrongPwdBody, _ := json.Marshal(map[string]string{
		"current_password": "WrongPassword123!",
		"new_password":     "BrandNewPass@2026!",
	})
	recWrongPwd := httptest.NewRecorder()
	reqWrongPwd := httptest.NewRequest("POST", "/change-password", bytes.NewReader(wrongPwdBody))
	reqWrongPwd.Header.Set("Authorization", "Bearer "+accessToken)
	router.ServeHTTP(recWrongPwd, reqWrongPwd)

	if recWrongPwd.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 Unauthorized on wrong current password, got %d", recWrongPwd.Code)
	}

	// 9. Test Change Password - Weak New Password
	weakPwdBody, _ := json.Marshal(map[string]string{
		"current_password": "Invostar@2026",
		"new_password":     "weak",
	})
	recWeakPwd := httptest.NewRecorder()
	reqWeakPwd := httptest.NewRequest("POST", "/change-password", bytes.NewReader(weakPwdBody))
	reqWeakPwd.Header.Set("Authorization", "Bearer "+accessToken)
	router.ServeHTTP(recWeakPwd, reqWeakPwd)

	if recWeakPwd.Code != http.StatusBadRequest {
		t.Errorf("expected 400 Bad Request on weak new password, got %d", recWeakPwd.Code)
	}

	// 10. Test Change Password - Success via POST /change-password
	validPwdBody, _ := json.Marshal(map[string]string{
		"current_password": "Invostar@2026",
		"new_password":     "BrandNewPass@2026!",
	})
	recValidPwd := httptest.NewRecorder()
	reqValidPwd := httptest.NewRequest("POST", "/change-password", bytes.NewReader(validPwdBody))
	reqValidPwd.Header.Set("Authorization", "Bearer "+accessToken)
	router.ServeHTTP(recValidPwd, reqValidPwd)

	if recValidPwd.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on change password, got %d. Body: %s", recValidPwd.Code, recValidPwd.Body.String())
	}

	// 11. Test Change Password - Success via PUT /password
	recValidPutPwd := httptest.NewRecorder()
	reqValidPutPwd := httptest.NewRequest("PUT", "/password", bytes.NewReader(validPwdBody))
	reqValidPutPwd.Header.Set("Authorization", "Bearer "+accessToken)
	router.ServeHTTP(recValidPutPwd, reqValidPutPwd)

	if recValidPutPwd.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on PUT /password, got %d. Body: %s", recValidPutPwd.Code, recValidPutPwd.Body.String())
	}
}
