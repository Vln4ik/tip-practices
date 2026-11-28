package middleware

import (
	"log"
	"net/http"
	"time"

	chimw "github.com/go-chi/chi/v5/middleware"
)

// Logger records the status actually written by a handler, including CORS replies.
func Logger(logger *log.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := chimw.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(rec, r)
			code := rec.Status()
			if code == 0 {
				code = http.StatusOK
			}
			logger.Printf("method=%s path=%q status=%d duration=%s", r.Method, r.URL.Path, code, time.Since(start))
		})
	}
}
