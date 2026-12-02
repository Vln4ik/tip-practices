package router

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/Vln4ik/tip-practices/pz10/internal/core"
	"github.com/Vln4ik/tip-practices/pz10/internal/http/middleware"
	"github.com/Vln4ik/tip-practices/pz10/internal/http/response"
	"github.com/Vln4ik/tip-practices/pz10/internal/platform/jwt"
	"github.com/Vln4ik/tip-practices/pz10/internal/platform/limit"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
)

type api struct {
	service *core.Service
	tokens  *jwt.Manager
	limiter *limit.Limiter
}

func decode(w http.ResponseWriter, r *http.Request, input any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	decoder.DisallowUnknownFields()
	if decoder.Decode(input) != nil || decoder.Decode(new(any)) != io.EOF {
		response.Error(w, http.StatusBadRequest, "invalid_json")
		return false
	}
	return true
}

func (a *api) login(w http.ResponseWriter, r *http.Request) {
	if !a.limiter.Allow(w, r) {
		response.Error(w, http.StatusTooManyRequests, "too_many_attempts")
		return
	}
	var input struct{ Email, Password string }
	if !decode(w, r, &input) {
		return
	}
	pair, err := a.service.Login(input.Email, input.Password)
	switch {
	case errors.Is(err, core.ErrInvalidCredentials):
		response.Error(w, http.StatusUnauthorized, "invalid_credentials")
	case err != nil:
		response.Error(w, http.StatusInternalServerError, "sign_error")
	default:
		response.JSON(w, http.StatusOK, pair)
	}
}

func (a *api) refresh(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Refresh string `json:"refresh"`
	}
	if !decode(w, r, &input) {
		return
	}
	pair, err := a.tokens.Renew(input.Refresh)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "invalid_refresh")
		return
	}
	response.JSON(w, http.StatusOK, pair)
}

func (a *api) profile(w http.ResponseWriter, r *http.Request) {
	identity, _ := middleware.CurrentUser(r)
	user, ok := a.service.Users.ByID(identity.ID)
	if !ok {
		response.Error(w, http.StatusNotFound, "not_found")
		return
	}
	response.JSON(w, http.StatusOK, user)
}

func (a *api) byID(w http.ResponseWriter, r *http.Request) {
	user, found := a.service.Users.ByID(chi.URLParam(r, "id"))
	if !found {
		response.Error(w, http.StatusNotFound, "not_found")
		return
	}
	response.JSON(w, http.StatusOK, user)
}

func (a *api) stats(w http.ResponseWriter, _ *http.Request) {
	response.JSON(w, http.StatusOK, map[string]int{"users": a.service.Users.Count()})
}

func New(service *core.Service, tokens *jwt.Manager, logger *log.Logger) http.Handler {
	a := api{service: service, tokens: tokens, limiter: limit.New(5, 5*time.Minute)}
	r := chi.NewRouter()
	r.Use(chimw.GetHead)
	r.Route("/api/v1", func(v1 chi.Router) {
		v1.Post("/login", a.login)
		v1.Post("/refresh", a.refresh)
		v1.Group(func(private chi.Router) {
			private.Use(middleware.AuthN(tokens))
			private.With(middleware.AuthZ("admin", "user")).Get("/me", a.profile)
			private.With(middleware.AuthZ("admin")).Get("/admin/stats", a.stats)
			private.With(middleware.AuthZ("admin", "user"), middleware.OwnerOrAdmin).Get("/users/{id}", a.byID)
		})
	})
	missing := func(w http.ResponseWriter, _ *http.Request) { response.Error(w, http.StatusNotFound, "not_found") }
	r.NotFound(missing)
	r.MethodNotAllowed(missing)
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		start := time.Now()
		rec := chimw.NewWrapResponseWriter(w, req.ProtoMajor)
		r.ServeHTTP(rec, req)
		logger.Printf("method=%s path=%s code=%d elapsed=%s", req.Method, req.URL.Path, rec.Status(), time.Since(start))
	})
}
