package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/google/uuid"
)

type user struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type health struct {
	Status string `json:"status"`
	Time   string `json:"time"`
}

func main() {
	addr, err := listenAddress(os.Getenv("APP_PORT"))
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{
		Addr:              addr,
		Handler:           routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Listening on http://%s", addr)
	log.Fatal(server.ListenAndServe())
}

func listenAddress(port string) (string, error) {
	if port == "" {
		port = "8080"
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return "", fmt.Errorf("APP_PORT must be a number from 1 to 65535")
	}
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(n)), nil
}

func routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", hello)
	mux.HandleFunc("GET /user", newUser)
	mux.HandleFunc("GET /health", showHealth)
	// Wrapping the mux also records its built-in 404 and 405 responses.
	return accessLog(mux, log.Default())
}

func hello(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if _, err := fmt.Fprintln(w, "Hello, world!"); err != nil {
		log.Printf("write greeting: %v", err)
	}
}

func newUser(w http.ResponseWriter, _ *http.Request) {
	id, err := uuid.NewRandom()
	if err != nil {
		log.Printf("generate user UUID: %v", err)
		http.Error(w, "cannot generate user ID", http.StatusInternalServerError)
		return
	}
	writeJSON(w, user{ID: id.String(), Name: "Gopher"})
}

func showHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, health{Status: "ok", Time: time.Now().UTC().Format(time.RFC3339)})
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}
