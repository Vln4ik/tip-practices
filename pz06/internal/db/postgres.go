package db

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"time"

	"github.com/Vln4ik/tip-practices/pz06/internal/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Connect opens a PostgreSQL pool and checks connectivity before returning.
func Connect(ctx context.Context, dsn string, diagnostics io.Writer) (*gorm.DB, error) {
	if dsn == "" {
		return nil, errors.New("DB_DSN is required")
	}
	gormLogger := logger.New(log.New(diagnostics, "", log.LstdFlags), logger.Config{
		LogLevel: logger.Warn, SlowThreshold: time.Second,
		IgnoreRecordNotFoundError: true, ParameterizedQueries: true,
	})
	d, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		TranslateError: true, DisableAutomaticPing: true, Logger: gormLogger,
	})
	if err != nil {
		return nil, fmt.Errorf("open PostgreSQL: %w", err)
	}
	pool, err := d.DB()
	if err != nil {
		return nil, err
	}
	pool.SetMaxOpenConns(20)
	pool.SetMaxIdleConns(10)
	pool.SetConnMaxLifetime(time.Hour)
	ping, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := pool.PingContext(ping); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping PostgreSQL: %w", err)
	}
	return d, nil
}

func Migrate(ctx context.Context, d *gorm.DB) error {
	return d.WithContext(ctx).AutoMigrate(&models.User{}, &models.Note{}, &models.Tag{})
}
