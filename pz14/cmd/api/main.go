package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/Vln4ik/tip-practices-09-16/pz14/internal/store"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func env(k, d string) string {
	if s := os.Getenv(k); s != "" {
		return s
	}
	return d
}
func send(w http.ResponseWriter, status int, x any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if x != nil {
		_ = json.NewEncoder(w).Encode(x)
	}
}
func errout(w http.ResponseWriter, e error) {
	if errors.Is(e, sql.ErrNoRows) {
		send(w, 404, map[string]string{"error": "not_found"})
	} else {
		log.Printf("database operation: %T", e)
		send(w, 500, map[string]string{"error": "store_error"})
	}
}
func bad(w http.ResponseWriter) { send(w, 400, map[string]string{"error": "invalid_input"}) }
func routes(s *store.Store) http.Handler {
	r := http.NewServeMux()
	r.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { send(w, 200, map[string]string{"status": "ok"}) })
	r.HandleFunc("GET /notes", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		limit := 20
		offset := 0
		var e error
		if q.Has("limit") {
			limit, e = strconv.Atoi(q.Get("limit"))
			if e != nil || limit < 1 || limit > 100 {
				bad(w)
				return
			}
		}
		if q.Has("offset") {
			offset, e = strconv.Atoi(q.Get("offset"))
			if e != nil || offset < 0 {
				bad(w)
				return
			}
		}
		var after *store.Cursor
		if raw := q.Get("after"); raw != "" {
			p := strings.Split(raw, ",")
			if len(p) != 2 || offset != 0 {
				bad(w)
				return
			}
			tm, e := time.Parse(time.RFC3339Nano, p[0])
			id, ierr := strconv.ParseInt(p[1], 10, 64)
			if e != nil || ierr != nil || id < 1 {
				bad(w)
				return
			}
			after = &store.Cursor{Time: tm, ID: id}
		}
		v, e := s.List(r.Context(), limit, offset, after, q.Get("q"))
		if e != nil {
			errout(w, e)
			return
		}
		if len(v) == limit {
			last := v[len(v)-1]
			w.Header().Set("X-Cursor", last.Created.UTC().Format(time.RFC3339Nano)+","+strconv.FormatInt(last.ID, 10))
		}
		send(w, 200, v)
	})
	r.HandleFunc("GET /notes/batch", func(w http.ResponseWriter, r *http.Request) {
		vs := strings.Split(r.URL.Query().Get("ids"), ",")
		if len(vs) > 100 {
			bad(w)
			return
		}
		ids := make([]int64, 0, len(vs))
		for _, v := range vs {
			id, e := strconv.ParseInt(v, 10, 64)
			if e != nil || id < 1 {
				bad(w)
				return
			}
			ids = append(ids, id)
		}
		n, e := s.Batch(r.Context(), ids)
		if e != nil {
			errout(w, e)
			return
		}
		send(w, 200, n)
	})
	r.HandleFunc("GET /notes/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, e := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if e != nil || id <= 0 {
			bad(w)
			return
		}
		n, c, e := s.Get(r.Context(), id)
		if e != nil {
			errout(w, e)
			return
		}
		w.Header().Set("X-Cache", c)
		send(w, 200, n)
	})
	r.HandleFunc("POST /notes", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Title, Content string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in) != nil || strings.TrimSpace(in.Title) == "" {
			bad(w)
			return
		}
		id, e := s.Create(r.Context(), strings.TrimSpace(in.Title), in.Content)
		if e != nil {
			errout(w, e)
			return
		}
		send(w, 201, map[string]int64{"id": id})
	})
	change := func(w http.ResponseWriter, r *http.Request) {
		id, e := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if e != nil || id <= 0 {
			bad(w)
			return
		}
		var in struct{ Title, Content *string }
		remove := r.Method == "DELETE"
		if !remove {
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in) != nil || (in.Title == nil && in.Content == nil) || (in.Title != nil && strings.TrimSpace(*in.Title) == "") {
				bad(w)
				return
			}
		}
		if e = s.Change(r.Context(), id, in.Title, in.Content, remove); e != nil {
			errout(w, e)
			return
		}
		if remove {
			w.WriteHeader(204)
			return
		}
		send(w, 200, map[string]int64{"id": id})
	}
	r.HandleFunc("PATCH /notes/{id}", change)
	r.HandleFunc("DELETE /notes/{id}", change)
	r.HandleFunc("GET /pool", func(w http.ResponseWriter, r *http.Request) {
		send(w, 200, map[string]sql.DBStats{"read": s.Read.Stats(), "write": s.Write.Stats()})
	})
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		c, cancel := context.WithTimeout(q.Context(), 5*time.Second)
		defer cancel()
		r.ServeHTTP(w, q.WithContext(c))
	})
}
func main() {
	base := os.Getenv("DATABASE_URL")
	n, e := strconv.Atoi(env("POOL_MAX", "8"))
	if e != nil {
		log.Fatal(e)
	}
	c, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	s, e := store.Open(c, env("READ_DSN", base), env("WRITE_DSN", base), os.Getenv("REDIS_ADDR"), env("CACHE_PREFIX", "pz14-note"), n, env("MODE", "optimized") == "optimized")
	if e != nil {
		log.Fatal(e)
	}
	defer s.Close()
	srv := http.Server{Addr: env("APP_ADDR", "127.0.0.1:8080"), Handler: routes(s), ReadHeaderTimeout: 4 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
