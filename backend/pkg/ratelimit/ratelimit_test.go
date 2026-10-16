package ratelimit_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/invostar/invostar/pkg/ratelimit"
	"github.com/redis/go-redis/v9"
)

func TestRateLimiterFailOpenOnOfflineRedis(t *testing.T) {
	client := redis.NewClient(&redis.Options{
		Addr: "127.0.0.1:9998", // Dead address
	})
	defer client.Close()

	limiter := ratelimit.New(client)

	middleware := limiter.Middleware(func(r *http.Request) string {
		return "test_ip"
	}, 10, time.Minute)

	handlerCalled := false
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerCalled = true
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/catalog/products", nil)

	handler.ServeHTTP(rec, req)

	// Since Redis is offline, rate limiter must fail open to keep business POS running
	if !handlerCalled {
		t.Errorf("expected handler to be called (fail-open mode) when Redis is unreachable")
	}
	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
}

