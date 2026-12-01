package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Vln4ik/tip-practices/pz07/internal/cache"
)

func run(ctx context.Context, redisAddr, password, httpAddr string) error {
	if redisAddr == "" {
		redisAddr = "127.0.0.1:6379"
	}
	if httpAddr == "" {
		httpAddr = "127.0.0.1:8080"
	}
	store := cache.New(redisAddr, password)
	defer store.Close()
	ping, cancel := context.WithTimeout(ctx, 2*time.Second)
	err := store.Ping(ping)
	cancel()
	if err != nil {
		return fmt.Errorf("connect to Redis: %w", err)
	}

	ln, err := net.Listen("tcp", httpAddr)
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler: newHandler(store), ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout: 5 * time.Second, IdleTimeout: time.Minute,
	}
	log.Printf("Listening on http://%s", ln.Addr())
	finished := make(chan error, 1)
	go func() { finished <- server.Serve(ln) }()
	select {
	case err := <-finished:
		return err
	case <-ctx.Done():
	}
	stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(stop); err != nil {
		_ = server.Close()
		return err
	}
	if err := <-finished; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Getenv("REDIS_ADDR"), os.Getenv("REDIS_PASSWORD"), os.Getenv("HTTP_ADDR")); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
