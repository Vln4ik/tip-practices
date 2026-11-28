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
	"strconv"
	"syscall"
	"time"

	"example.com/pz3-http/internal/api"
	"example.com/pz3-http/internal/storage"
)

func listenAddress(port string) (string, error) {
	if port == "" {
		port = "8080"
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return "", fmt.Errorf("PORT must be an integer from 1 to 65535")
	}
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(n)), nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Getenv("PORT")); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func run(ctx context.Context, port string) error {
	addr, err := listenAddress(port)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	logger := log.Default()
	srv := &http.Server{
		Handler:           api.NewHandler(storage.NewMemoryStore(), logger),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       time.Minute,
	}
	logger.Printf("listening on http://%s", ln.Addr())
	return serve(ctx, srv, ln, logger)
}

// Shutdown closes the listener first and allows running handlers to finish.
// Wait for Shutdown as well as Serve before returning to main.
func serve(ctx context.Context, srv *http.Server, ln net.Listener, logger *log.Logger) error {
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	select {
	case err := <-served:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	logger.Print("shutdown: draining active requests")
	drain, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(drain); err != nil {
		_ = srv.Close()
		<-served
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-served; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	logger.Print("shutdown complete")
	return nil
}
