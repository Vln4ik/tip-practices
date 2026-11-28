package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"example.com/pz4-todo/internal/task"
	"example.com/pz4-todo/pkg/middleware"
)

func newRouter(repo *task.Repo, logger *log.Logger) chi.Router {
	r := chi.NewRouter()
	r.Use(chimw.RequestID, middleware.Logger(logger), chimw.Recoverer, middleware.SimpleCORS)
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		task.Error(w, http.StatusNotFound, "route not found")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		allow := []string{http.MethodOptions}
		for _, method := range []string{"GET", "POST", "PUT", "DELETE"} {
			if r.Match(chi.NewRouteContext(), method, req.URL.Path) {
				allow = append(allow, method)
			}
		}
		w.Header().Set("Allow", strings.Join(allow, ", "))
		task.Error(w, http.StatusMethodNotAllowed, "method not allowed")
	})
	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if _, err := io.WriteString(w, "OK"); err != nil {
			logger.Printf("write health response: %v", err)
		}
	})
	h := task.NewHandler(repo, logger)
	r.Route("/api", func(api chi.Router) {
		api.Mount("/tasks", h.Routes())
		api.Route("/v1", func(v1 chi.Router) { v1.Mount("/tasks", h.Routes()) })
	})
	// The additional exercises also use the short spelling /tasks.
	r.Mount("/tasks", h.Routes())
	return r
}

func run(ctx context.Context, port, path string, logger *log.Logger) error {
	if port == "" {
		port = "8080"
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return errors.New("PORT must be an integer from 1 to 65535")
	}
	if path == "" {
		path = "data/tasks.json"
	}
	repo, err := task.OpenRepo(path)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(n)))
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: newRouter(repo, logger), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute}
	logger.Printf("listening on http://%s", ln.Addr())
	finished := make(chan error, 1)
	go func() { finished <- srv.Serve(ln) }()
	select {
	case err := <-finished:
		return err
	case <-ctx.Done():
	}
	timeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(timeout); err != nil {
		_ = srv.Close()
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-finished; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	logger.Print("shutdown complete")
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Getenv("PORT"), os.Getenv("TODO_FILE"), log.Default()); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
