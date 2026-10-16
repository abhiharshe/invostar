package ratelimit

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/invostar/invostar/pkg/response"
	"github.com/redis/go-redis/v9"
)

// Limiter manages sliding window rate limits using Redis.
type Limiter struct {
	client *redis.Client
}

// New creates a new Limiter instance.
func New(client *redis.Client) *Limiter {
	return &Limiter{client: client}
}

// Allow evaluates a sliding window rate limit for a specific key.
// Returns (allowed bool, remaining int, retryAfter time.Duration, err error).
func (l *Limiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, int, time.Duration, error) {
	now := time.Now().UnixNano()
	windowNano := window.Nanoseconds()
	clearBefore := now - windowNano
	redisKey := fmt.Sprintf("ratelimit:%s", key)

	pipe := l.client.Pipeline()
	// Remove events outside current sliding window
	pipe.ZRemRangeByScore(ctx, redisKey, "0", strconv.FormatInt(clearBefore, 10))
	// Count events within current window
	countCmd := pipe.ZCard(ctx, redisKey)
	// Add current event
	pipe.ZAdd(ctx, redisKey, redis.Z{Score: float64(now), Member: strconv.FormatInt(now, 10)})
	// Refresh TTL on the key
	pipe.Expire(ctx, redisKey, window)

	_, err := pipe.Exec(ctx)
	if err != nil {
		return true, limit, 0, fmt.Errorf("executing rate limit pipeline: %w", err)
	}

	currentCount := int(countCmd.Val())
	if currentCount >= limit {
		retryAfter := window
		return false, 0, retryAfter, nil
	}

	remaining := limit - (currentCount + 1)
	if remaining < 0 {
		remaining = 0
	}
	return true, remaining, 0, nil
}

// Middleware creates an HTTP rate limiting middleware.
type KeyFunc func(r *http.Request) string

func (l *Limiter) Middleware(keyFunc KeyFunc, limit int, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := keyFunc(r)
			if key == "" {
				key = r.RemoteAddr
			}

			allowed, remaining, retryAfter, err := l.Allow(r.Context(), key, limit, window)
			if err != nil {
				// Fail open on Redis connectivity error to prevent service outage
				next.ServeHTTP(w, r)
				return
			}

			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(limit))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))

			if !allowed {
				w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
				response.Error(w, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Too many requests. Please slow down.", map[string]interface{}{
					"retry_after_seconds": int(retryAfter.Seconds()),
				})
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

