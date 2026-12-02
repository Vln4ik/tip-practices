package config

import (
	"errors"
	"fmt"
	"os"
	"time"
)

type Config struct {
	Address               string
	DemoPassword          string
	Algorithm             string
	Secret                []byte
	AccessTTL, RefreshTTL time.Duration
}

func env(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func Load() (Config, error) {
	cfg := Config{
		Address:      env("APP_ADDR", "127.0.0.1:"+env("APP_PORT", "8080")),
		DemoPassword: os.Getenv("DEMO_PASSWORD"),
		Algorithm:    env("JWT_ALG", "RS256"),
		Secret:       []byte(os.Getenv("JWT_SECRET")),
	}
	if len(cfg.DemoPassword) < 8 || len(cfg.DemoPassword) > 72 {
		return Config{}, errors.New("DEMO_PASSWORD must be 8..72 bytes")
	}
	var err error
	cfg.AccessTTL, err = time.ParseDuration(env("JWT_TTL", "15m"))
	if err != nil {
		return Config{}, fmt.Errorf("JWT_TTL: %w", err)
	}
	cfg.RefreshTTL, err = time.ParseDuration(env("JWT_REFRESH_TTL", "168h"))
	if err != nil {
		return Config{}, fmt.Errorf("JWT_REFRESH_TTL: %w", err)
	}
	return cfg, nil
}
