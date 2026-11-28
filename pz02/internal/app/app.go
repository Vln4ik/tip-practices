package app

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"example.com/pz2/myapp/internal/app/handlers"
	"example.com/pz2/myapp/utils"
)

// Run starts the HTTP server at addr.
func Run(addr string) error {
	server := &http.Server{
		Addr:              addr,
		Handler:           newHandler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("Server is starting on %s", addr)
	return server.ListenAndServe()
}

func newHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", home)
	mux.HandleFunc("/ping", handlers.Ping)
	mux.HandleFunc("/fail", func(w http.ResponseWriter, _ *http.Request) {
		utils.WriteErr(w, http.StatusBadRequest, "bad_request_example")
	})
	return withRequestLog(mux)
}

func home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		utils.WriteErr(w, http.StatusNotFound, "not_found")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if _, err := fmt.Fprintln(w, "Hello, Go project structure!"); err != nil {
		log.Printf("write greeting: %v", err)
	}
}

func withRequestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-Id")
		if id == "" {
			var err error
			id, err = utils.NewID16()
			if err != nil {
				log.Printf("generate request ID: %v", err)
				utils.WriteErr(w, http.StatusInternalServerError, "request_id_unavailable")
				return
			}
		}
		w.Header().Set("X-Request-Id", id)
		utils.LogRequest(r, id)
		next.ServeHTTP(w, r)
	})
}
