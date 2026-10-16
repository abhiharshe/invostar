package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

var ErrCacheMiss = errors.New("cache: key not found")

// Cache wraps a Redis client for structured, JSON-serialized caching with tenant isolation.
type Cache struct {
	client *redis.Client
	prefix string
}

// Config defines connection and namespace parameters for the cache client.
type Config struct {
	Client *redis.Client
	Prefix string // e.g. "invostar:"
}

// New creates a new Cache instance.
func New(cfg Config) *Cache {
	prefix := cfg.Prefix
	if prefix == "" {
		prefix = "invostar:"
	}
	return &Cache{
		client: cfg.Client,
		prefix: prefix,
	}
}

// formatKey prefixes the key with the namespace.
func (c *Cache) formatKey(key string) string {
	return fmt.Sprintf("%s%s", c.prefix, key)
}

// Set stores a value serialized as JSON with the specified TTL.
func (c *Cache) Set(ctx context.Context, key string, val interface{}, ttl time.Duration) error {
	data, err := json.Marshal(val)
	if err != nil {
		return fmt.Errorf("serializing cache value: %w", err)
	}
	return c.client.Set(ctx, c.formatKey(key), data, ttl).Err()
}

// Get retrieves a key, deserializing the JSON payload into dest. Returns ErrCacheMiss if not found.
func (c *Cache) Get(ctx context.Context, key string, dest interface{}) error {
	val, err := c.client.Get(ctx, c.formatKey(key)).Bytes()
	if errors.Is(err, redis.Nil) {
		return ErrCacheMiss
	}
	if err != nil {
		return fmt.Errorf("retrieving cache key: %w", err)
	}

	if err := json.Unmarshal(val, dest); err != nil {
		return fmt.Errorf("deserializing cache value: %w", err)
	}
	return nil
}

// Delete removes a specific key from the cache.
func (c *Cache) Delete(ctx context.Context, key string) error {
	return c.client.Del(ctx, c.formatKey(key)).Err()
}

// DeletePrefix scans and deletes all keys matching a specific prefix pattern.
func (c *Cache) DeletePrefix(ctx context.Context, prefixPattern string) error {
	pattern := fmt.Sprintf("%s%s*", c.prefix, prefixPattern)
	var cursor uint64
	for {
		keys, nextCursor, err := c.client.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return fmt.Errorf("scanning keys by prefix: %w", err)
		}

		if len(keys) > 0 {
			if err := c.client.Del(ctx, keys...).Err(); err != nil {
				return fmt.Errorf("deleting matched keys: %w", err)
			}
		}

		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}
	return nil
}

