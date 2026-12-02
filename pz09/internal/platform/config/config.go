package config

import (
	"errors"
	"os"
	"strconv"
)

type Config struct {
	DSN        string
	Address    string
	BcryptCost int
}

func Load() (Config, error) {
	cfg := Config{DSN: os.Getenv("DB_DSN"), Address: os.Getenv("APP_ADDR"), BcryptCost: 12}
	if cfg.DSN == "" {
		return Config{}, errors.New("DB_DSN required")
	}
	if cfg.Address == "" {
		cfg.Address = "127.0.0.1:8080"
	}
	if raw := os.Getenv("BCRYPT_COST"); raw != "" {
		cost, err := strconv.Atoi(raw)
		if err != nil || cost < 10 || cost > 16 {
			return Config{}, errors.New("BCRYPT_COST must be 10..16")
		}
		cfg.BcryptCost = cost
	}
	return cfg, nil
}
