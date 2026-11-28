package router

import (
	"context"
	"encoding/json"
	"github.com/Vln4ik/tip-practices-09-16/pz10/internal/platform/limit"
	"github.com/Vln4ik/tip-practices-09-16/pz10/internal/token"
	"golang.org/x/crypto/bcrypt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

type account struct {
	user token.Principal
	hash []byte
}
type claimsKey struct{}

func jsonReply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, code int, msg string) {
	jsonReply(w, code, map[string]any{"error": msg, "details": http.StatusText(code)})
}
func body(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		fail(w, 400, "invalid_json")
		return false
	}
	return true
}
func authn(m *token.Manager, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			fail(w, 401, "unauthorized")
			return
		}
		c, e := m.Access(parts[1])
		if e != nil {
			fail(w, 401, "unauthorized")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), claimsKey{}, c)))
	}
}
func roles(next http.HandlerFunc, allowed ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := r.Context().Value(claimsKey{}).(*token.Claims)
		for _, role := range allowed {
			if c.Role == role {
				next(w, r)
				return
			}
		}
		fail(w, 403, "forbidden")
	}
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(n int) { w.code = n; w.ResponseWriter.WriteHeader(n) }
func Build(m *token.Manager, password string, logger *log.Logger) (http.Handler, error) {
	users := map[string]account{}
	profiles := map[string]token.Principal{}
	for _, u := range []token.Principal{{ID: "1", Email: "admin@example.com", Role: "admin"}, {ID: "2", Email: "user@example.com", Role: "user"}} {
		h, e := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if e != nil {
			return nil, e
		}
		users[u.Email] = account{u, h}
		profiles[u.ID] = u
	}
	lim := limit.New(5, 5*time.Minute)
	r := http.NewServeMux()
	r.HandleFunc("POST /api/v1/login", func(w http.ResponseWriter, r *http.Request) {
		if !lim.Allow(w, r) {
			fail(w, 429, "too_many_attempts")
			return
		}
		var in struct{ Email, Password string }
		if !body(w, r, &in) {
			return
		}
		u, ok := users[strings.ToLower(strings.TrimSpace(in.Email))]
		hash := u.hash
		if !ok {
			hash = users["user@example.com"].hash
		}
		e := bcrypt.CompareHashAndPassword(hash, []byte(in.Password))
		if e != nil || !ok {
			fail(w, 401, "invalid_credentials")
			return
		}
		p, e := m.Issue(u.user)
		if e != nil {
			fail(w, 500, "sign_error")
			return
		}
		jsonReply(w, 200, p)
	})
	r.HandleFunc("POST /api/v1/refresh", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Refresh string `json:"refresh"`
		}
		if !body(w, r, &in) {
			return
		}
		p, e := m.Renew(in.Refresh)
		if e != nil {
			fail(w, 401, "invalid_refresh")
			return
		}
		jsonReply(w, 200, p)
	})
	r.HandleFunc("GET /api/v1/me", authn(m, roles(func(w http.ResponseWriter, r *http.Request) {
		c := r.Context().Value(claimsKey{}).(*token.Claims)
		jsonReply(w, 200, profiles[c.Subject])
	}, "admin", "user")))
	r.HandleFunc("GET /api/v1/admin/stats", authn(m, roles(func(w http.ResponseWriter, r *http.Request) { jsonReply(w, 200, map[string]int{"users": len(users)}) }, "admin")))
	r.HandleFunc("GET /api/v1/users/{id}", authn(m, roles(func(w http.ResponseWriter, r *http.Request) {
		c := r.Context().Value(claimsKey{}).(*token.Claims)
		id := r.PathValue("id")
		if c.Role != "admin" && c.Subject != id {
			fail(w, 403, "forbidden")
			return
		}
		u, ok := profiles[id]
		if !ok {
			fail(w, 404, "not_found")
			return
		}
		jsonReply(w, 200, u)
	}, "admin", "user")))
	r.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { fail(w, 404, "not_found") })
	return http.HandlerFunc(func(w http.ResponseWriter, rq *http.Request) {
		start := time.Now()
		wr := &statusWriter{w, 200}
		r.ServeHTTP(wr, rq)
		logger.Printf("method=%s path=%s code=%d elapsed=%s", rq.Method, rq.URL.Path, wr.code, time.Since(start))
	}), nil
}
