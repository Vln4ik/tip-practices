package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/Vln4ik/tip-practices/pz09/internal/http/handlers"
	"github.com/Vln4ik/tip-practices/pz09/internal/platform/config"
	"github.com/Vln4ik/tip-practices/pz09/internal/repo"
	"github.com/go-chi/chi/v5"
)

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	setup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := repo.Open(setup, cfg.DSN)
	if err != nil {
		return err
	}
	defer db.Close()
	users := repo.Users{DB: db}
	if err := users.Migrate(setup); err != nil {
		return err
	}
	auth, err := handlers.New(users, cfg.BcryptCost)
	if err != nil {
		return err
	}
	r := chi.NewRouter()
	r.Post("/auth/register", auth.Register)
	r.Post("/auth/login", auth.Login)
	server := http.Server{Addr: cfg.Address, Handler: r, ReadHeaderTimeout: 4 * time.Second}
	return server.ListenAndServe()
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
