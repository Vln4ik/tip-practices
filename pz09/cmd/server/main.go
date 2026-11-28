package main

import (
	"context"
	"database/sql"
	"github.com/Vln4ik/tip-practices-09-16/pz09/internal/http/handlers"
	"github.com/Vln4ik/tip-practices-09-16/pz09/internal/repo"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"
)

func main() {
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		log.Fatal("DB_DSN required")
	}
	d, e := sql.Open("postgres", dsn)
	if e != nil {
		log.Fatal(e)
	}
	defer d.Close()
	d.SetMaxOpenConns(8)
	d.SetMaxIdleConns(4)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	users := repo.Users{DB: d}
	if e = users.Migrate(ctx); e != nil {
		log.Fatal(e)
	}
	cost := 12
	if raw := os.Getenv("BCRYPT_COST"); raw != "" {
		cost, e = strconv.Atoi(raw)
		if e != nil || cost < 10 || cost > 16 {
			log.Fatal("BCRYPT_COST must be 10..16")
		}
	}
	h, e := handlers.New(users, cost)
	if e != nil {
		log.Fatal(e)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/register", h.Register)
	mux.HandleFunc("POST /auth/login", h.Login)
	addr := os.Getenv("APP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	s := http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 4 * time.Second}
	log.Fatal(s.ListenAndServe())
}
