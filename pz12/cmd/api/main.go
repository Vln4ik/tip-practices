// Package main implements the Notes REST API.
//
// @title Notes API
// @version 1.0.0
// @description Create, read, list, update and delete notes. Mutations require a bearer credential.
// @contact.name Notes API maintainers
// @contact.url https://github.com/Vln4ik/tip-practices-09-16
// @host 127.0.0.1:8080
// @schemes http
// @BasePath /api/v1
// @tag.name notes
// @tag.description Operations on notes.
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Enter Bearer followed by the local NOTES_BEARER value.
package main

import (
	"github.com/Vln4ik/tip-practices-09-16/pz12/docs"
	"github.com/Vln4ik/tip-practices-09-16/pz12/internal/core/service"
	httpx "github.com/Vln4ik/tip-practices-09-16/pz12/internal/http"
	"github.com/Vln4ik/tip-practices-09-16/pz12/internal/repo"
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
	r := httpx.Router(service.Service{Repo: repo.NewMemory()}, os.Getenv("NOTES_BEARER"))
	docs.Mount(r)
	server := http.Server{Addr: addr, Handler: r, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second}
	log.Fatal(server.ListenAndServe())
}
