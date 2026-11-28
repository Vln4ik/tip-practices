package httpx

import (
	"crypto/subtle"
	"github.com/Vln4ik/tip-practices-09-16/pz12/internal/core/service"
	"github.com/Vln4ik/tip-practices-09-16/pz12/internal/http/handlers"
	"github.com/go-chi/chi/v5"
	"net/http"
)

func Router(s service.Service, bearer string) *chi.Mux {
	r := chi.NewRouter()
	const path = "/api/v1/notes"
	h := handlers.Handler{Service: s, Prefix: path}
	r.Get(path, h.List)
	r.Get(path+"/{id}", h.Get)
	r.Group(func(w chi.Router) {
		w.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
				if bearer == "" || subtle.ConstantTimeCompare([]byte(req.Header.Get("Authorization")), []byte("Bearer "+bearer)) != 1 {
					handlers.JSON(res, 401, handlers.Error{Error: "unauthorized"})
					return
				}
				next.ServeHTTP(res, req)
			})
		})
		w.Post(path, h.Create)
		w.Patch(path+"/{id}", h.Patch)
		w.Delete(path+"/{id}", h.Delete)
	})
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		handlers.JSON(w, 404, handlers.Error{Error: "not_found"})
	})
	return r
}
