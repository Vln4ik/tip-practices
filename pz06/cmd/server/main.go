package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Vln4ik/tip-practices/pz06/internal/db"
	httpapi "github.com/Vln4ik/tip-practices/pz06/internal/http"
)

func run(ctx context.Context, dsn, addr string) error {
	d, err := db.Connect(ctx, dsn, os.Stderr)
	if err != nil {
		return err
	}
	pool, err := d.DB()
	if err != nil {
		return err
	}
	defer pool.Close()
	migration, cancel := context.WithTimeout(ctx, 30*time.Second)
	err = db.Migrate(migration, d)
	cancel()
	if err != nil {
		return err
	}
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: httpapi.BuildRouter(d), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: time.Minute}
	log.Printf("listening on http://%s", ln.Addr())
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
	if err := run(ctx, os.Getenv("DB_DSN"), os.Getenv("HTTP_ADDR")); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
