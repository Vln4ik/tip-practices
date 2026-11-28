// Package cache stores short-lived strings in Redis database 0.
package cache

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	ErrNotFound  = errors.New("key not found")
	ErrWrongType = errors.New("key holds a non-string value")
)

// go-redis represents the two Redis TTL sentinel replies as raw time.Duration
// values. A normal TTL, including zero seconds, is a duration in seconds.
const (
	NoExpiration time.Duration = -1
	keyMissing   time.Duration = -2
)

type Cache struct{ client *redis.Client }

func New(addr, password string) *Cache {
	return &Cache{client: redis.NewClient(&redis.Options{
		Addr: addr, Password: password, DB: 0,
		DialTimeout: time.Second, ReadTimeout: time.Second, WriteTimeout: time.Second,
		ContextTimeoutEnabled: true, MaxRetries: -1,
	})}
}

func (c *Cache) Ping(ctx context.Context) error {
	return c.client.Ping(ctx).Err()
}

func (c *Cache) Close() error { return c.client.Close() }

func (c *Cache) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	return c.client.Set(ctx, key, value, ttl).Err()
}

func (c *Cache) Get(ctx context.Context, key string) (string, error) {
	v, err := c.client.Get(ctx, key).Result()
	switch {
	case errors.Is(err, redis.Nil):
		return "", ErrNotFound
	case redis.HasErrorPrefix(err, "WRONGTYPE"):
		return "", ErrWrongType
	default:
		return v, err
	}
}

func (c *Cache) TTL(ctx context.Context, key string) (time.Duration, error) {
	ttl, err := c.client.TTL(ctx, key).Result()
	if err == nil && ttl == keyMissing {
		return 0, ErrNotFound
	}
	return ttl, err
}
