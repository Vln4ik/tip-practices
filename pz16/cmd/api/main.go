package main

import (
	"context"
	"database/sql"
	"github.com/Vln4ik/tip-practices-09-16/pz16/internal/core/service"
	"github.com/Vln4ik/tip-practices-09-16/pz16/internal/db"
	httpx "github.com/Vln4ik/tip-practices-09-16/pz16/internal/http"
	"github.com/Vln4ik/tip-practices-09-16/pz16/internal/repo"
	_ "github.com/lib/pq"
	"log"
	"net/http"
	"os"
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
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if e = db.Migrate(ctx, d); e != nil {
		log.Fatal(e)
	}
	addr := os.Getenv("APP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	s := http.Server{Addr: addr, Handler: httpx.Router(service.Service{Repo: repo.Postgres{DB: d}}), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(s.ListenAndServe())
}
