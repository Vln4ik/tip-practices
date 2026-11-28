package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/Vln4ik/tip-practices-09-16/pz09/internal/platform/limit"
	"github.com/Vln4ik/tip-practices-09-16/pz09/internal/repo"
	"golang.org/x/crypto/bcrypt"
	"io"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

type Auth struct {
	users repo.Users
	cost  int
	dummy []byte
	lim   *limit.Limiter
}

func New(users repo.Users, cost int) (*Auth, error) {
	dummy, e := bcrypt.GenerateFromPassword([]byte("unused-local-comparison"), cost)
	if e != nil {
		return nil, e
	}
	return &Auth{users, cost, dummy, limit.New(5, 5*time.Minute)}, nil
}
func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, code int, s string) {
	reply(w, code, map[string]string{"error": s})
}

type credentials struct{ Email, Password string }

func input(w http.ResponseWriter, r *http.Request) (credentials, bool) {
	var v credentials
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&v) != nil || d.Decode(new(any)) != io.EOF {
		failure(w, 400, "invalid_json")
		return v, false
	}
	v.Email = strings.ToLower(strings.TrimSpace(v.Email))
	addr, e := mail.ParseAddress(v.Email)
	if e != nil || addr.Address != v.Email || len(v.Email) > 255 || v.Password == "" {
		failure(w, 400, "invalid_credentials_format")
		return v, false
	}
	return v, true
}
func (h *Auth) Register(w http.ResponseWriter, r *http.Request) {
	v, ok := input(w, r)
	if !ok {
		return
	}
	if utf8.RuneCountInString(v.Password) < 8 || len(v.Password) > 72 {
		failure(w, 400, "password_length")
		return
	}
	hash, e := bcrypt.GenerateFromPassword([]byte(v.Password), h.cost)
	if e != nil {
		failure(w, 500, "hash_failed")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	u, e := h.users.Create(ctx, v.Email, hash)
	if errors.Is(e, repo.ErrTaken) {
		failure(w, 409, "email_taken")
		return
	}
	if e != nil {
		failure(w, 500, "db_error")
		return
	}
	reply(w, 201, map[string]any{"status": "ok", "user": u})
}
func (h *Auth) Login(w http.ResponseWriter, r *http.Request) {
	if !h.lim.Allow(w, r) {
		failure(w, 429, "too_many_attempts")
		return
	}
	v, ok := input(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	u, e := h.users.ByEmail(ctx, v.Email)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		failure(w, 500, "db_error")
		return
	}
	hash := u.PasswordHash
	if errors.Is(e, sql.ErrNoRows) {
		hash = h.dummy
	}
	match := bcrypt.CompareHashAndPassword(hash, []byte(v.Password))
	if e != nil || match != nil {
		failure(w, 401, "invalid_credentials")
		return
	}
	reply(w, 200, map[string]any{"status": "ok", "user": u})
}
