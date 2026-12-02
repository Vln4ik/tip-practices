package httpx

import (
	"log"
	"net/http"

	"github.com/Vln4ik/tip-practices/pz16/internal/core/service"
	"github.com/Vln4ik/tip-practices/pz16/internal/http/handlers"
	"github.com/go-chi/chi/v5"
)

func Router(s service.Service) *chi.Mux {
	return NewRouter(s, log.Default())
}

func NewRouter(s service.Service, logger *log.Logger) *chi.Mux {
	r := chi.NewRouter()
	const path = "/notes"
	h := handlers.Handler{Service: s, Prefix: path, Logger: logger}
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
