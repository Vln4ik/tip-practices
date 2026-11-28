package main

import (
	"github.com/Vln4ik/tip-practices-09-16/pz11/internal/core/service"
	httpx "github.com/Vln4ik/tip-practices-09-16/pz11/internal/http"
	"github.com/Vln4ik/tip-practices-09-16/pz11/internal/repo"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	addr := os.Getenv("APP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	server := http.Server{Addr: addr, Handler: httpx.Router(service.Service{Repo: repo.NewMemory()}), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second}
	log.Fatal(server.ListenAndServe())
}
