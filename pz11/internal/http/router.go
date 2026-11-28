package httpx

import (
	"github.com/Vln4ik/tip-practices-09-16/pz11/internal/core/service"
	"github.com/Vln4ik/tip-practices-09-16/pz11/internal/http/handlers"
	"github.com/go-chi/chi/v5"
	"net/http"
)

func Router(s service.Service) *chi.Mux {
	r := chi.NewRouter()
	const path = "/api/v1/notes"
	h := handlers.Handler{Service: s, Prefix: path}
	r.Get(path, h.List)
	r.Get(path+"/{id}", h.Get)
	r.Post(path, h.Create)
	r.Patch(path+"/{id}", h.Patch)
	r.Delete(path+"/{id}", h.Delete)
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		handlers.JSON(w, 404, handlers.Error{Error: "not_found"})
	})
	return r
}
