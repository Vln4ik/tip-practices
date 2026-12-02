package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"

	"github.com/Vln4ik/tip-practices/pz16/internal/core"
	"github.com/Vln4ik/tip-practices/pz16/internal/core/service"
	"github.com/go-chi/chi/v5"
)

type Handler struct {
	Service service.Service
	Prefix  string
	Logger  *log.Logger
}
type Error struct {
	Error string `json:"error" example:"not_found"`
}

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func (h Handler) fail(w http.ResponseWriter, operation string, err error) {
	switch {
	case errors.Is(err, core.ErrInvalid):
		JSON(w, 400, Error{"invalid_input"})
	case errors.Is(err, core.ErrMissing):
		JSON(w, 404, Error{"not_found"})
	default:
		var dbError interface{ SQLState() string }
		if errors.As(err, &dbError) {
			h.Logger.Printf("operation=%s sqlstate=%s", operation, dbError.SQLState())
		} else {
			h.Logger.Printf("operation=%s error_type=%T", operation, err)
		}
		JSON(w, 500, Error{"internal_error"})
	}
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		JSON(w, http.StatusBadRequest, Error{"invalid_input"})
		return false
	}
	return true
}
func identifier(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		JSON(w, http.StatusBadRequest, Error{"invalid_input"})
		return 0, false
	}
	return id, true
}
func (h Handler) List(w http.ResponseWriter, r *http.Request) {
	q := core.Query{Page: 1, Limit: 20, Text: r.URL.Query().Get("q")}
	if v := r.URL.Query().Get("page"); v != "" {
		q.Page, _ = strconv.Atoi(v)
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		q.Limit, _ = strconv.Atoi(v)
	}
	notes, total, err := h.Service.List(r.Context(), q)
	if err != nil {
		h.fail(w, "notes.list", err)
		return
	}
	w.Header().Set("X-Total-Count", strconv.Itoa(total))
	JSON(w, 200, notes)
}
func (h Handler) Create(w http.ResponseWriter, r *http.Request) {
	var in core.NoteCreate
	if !decode(w, r, &in) {
		return
	}
	n, err := h.Service.Create(r.Context(), in)
	if err != nil {
		h.fail(w, "notes.create", err)
		return
	}
	w.Header().Set("Location", h.Prefix+"/"+strconv.FormatInt(n.ID, 10))
	JSON(w, 201, n)
}
func (h Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := identifier(w, r)
	if !ok {
		return
	}
	n, err := h.Service.Get(r.Context(), id)
	if err != nil {
		h.fail(w, "notes.get", err)
		return
	}
	JSON(w, 200, n)
}
func (h Handler) Patch(w http.ResponseWriter, r *http.Request) {
	id, ok := identifier(w, r)
	if !ok {
		return
	}
	var in core.NoteUpdate
	if !decode(w, r, &in) {
		return
	}
	n, err := h.Service.Patch(r.Context(), id, in)
	if err != nil {
		h.fail(w, "notes.patch", err)
		return
	}
	JSON(w, 200, n)
}
func (h Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := identifier(w, r)
	if !ok {
		return
	}
	if err := h.Service.Delete(r.Context(), id); err != nil {
		h.fail(w, "notes.delete", err)
		return
	}
	w.WriteHeader(204)
}
