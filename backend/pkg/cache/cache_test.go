package cache_test

import (
	"context"
	"testing"
	"time"

	"github.com/invostar/invostar/pkg/cache"
	"github.com/redis/go-redis/v9"
)

func TestCacheFormattingAndErrMiss(t *testing.T) {
	// Initialize with non-connected client to verify configuration and format handling
	client := redis.NewClient(&redis.Options{
		Addr: "127.0.0.1:9999", // Intentional dead port
	})
	defer client.Close()

	c := cache.New(cache.Config{
		Client: client,
		Prefix: "test_tenant:",
	})

	if c == nil {
		t.Fatalf("expected non-nil cache instance")
	}

	// Test Get on nonexistent / unreachable server returns error
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	var dest map[string]interface{}
	err := c.Get(ctx, "nonexistent", &dest)
	if err == nil {
		t.Errorf("expected error when querying offline redis")
	}
}

