package handlers

import (
	"encoding/json"
	"errors"
	"github.com/Vln4ik/tip-practices/pz12/internal/core"
	"github.com/Vln4ik/tip-practices/pz12/internal/core/service"
	"github.com/go-chi/chi/v5"
	"io"
	"log"
	"net/http"
	"strconv"
)

type Handler struct {
	Service service.Service
	Prefix  string
}
type Error struct {
	Error string `json:"error" example:"not_found"`
}

func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, core.ErrInvalid):
		JSON(w, 400, Error{"invalid_input"})
	case errors.Is(err, core.ErrMissing):
		JSON(w, 404, Error{"not_found"})
	default:
		log.Printf("notes repository: %T", err)
		JSON(w, 500, Error{"internal_error"})
	}
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		fail(w, core.ErrInvalid)
		return false
	}
	if d.Decode(new(any)) != io.EOF {
		fail(w, core.ErrInvalid)
		return false
	}
	return true
}
func identifier(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		fail(w, core.ErrInvalid)
		return 0, false
	}
	return id, true
}

// List godoc
// @Summary List notes
// @Description Filter by title and paginate in descending ID order.
// @ID listNotes
// @Tags notes
// @Accept json
// @Produce json
// @Param page query int false "Page" minimum(1) maximum(1000000) default(1)
// @Param limit query int false "Page size" minimum(1) maximum(100) default(20)
// @Param q query string false "Title substring"
// @Success 200 {array} core.Note
// @Header 200 {integer} X-Total-Count "Matches before pagination"
// @Failure 400 {object} Error
// @Failure 500 {object} Error
// @Router /notes [get]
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
		fail(w, err)
		return
	}
	w.Header().Set("X-Total-Count", strconv.Itoa(total))
	JSON(w, 200, notes)
}

// Create godoc
// @Summary Create a note
// @Description Create a note and return its URI in Location.
// @ID createNote
// @Tags notes
// @Accept json
// @Produce json
// @Param input body core.NoteCreate true "Note to create"
// @Success 201 {object} core.Note
// @Header 201 {string} Location "New resource"
// @Failure 400 {object} Error
// @Failure 401 {object} Error
// @Failure 500 {object} Error
// @Security BearerAuth
// @Router /notes [post]
func (h Handler) Create(w http.ResponseWriter, r *http.Request) {
	var in core.NoteCreate
	if !decode(w, r, &in) {
		return
	}
	n, err := h.Service.Create(r.Context(), in)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Location", h.Prefix+"/"+strconv.FormatInt(n.ID, 10))
	JSON(w, 201, n)
}

// Get godoc
// @Summary Get one note
// @Description Read the stored note by its positive integer ID.
// @ID getNote
// @Tags notes
// @Accept json
// @Produce json
// @Param id path int true "Note ID" minimum(1)
// @Success 200 {object} core.Note
// @Failure 400 {object} Error
// @Failure 404 {object} Error
// @Failure 500 {object} Error
// @Router /notes/{id} [get]
func (h Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := identifier(w, r)
	if !ok {
		return
	}
	n, err := h.Service.Get(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	JSON(w, 200, n)
}

// Patch godoc
// @Summary Change note fields
// @Description Replace only supplied fields and preserve createdAt.
// @ID patchNote
// @Tags notes
// @Accept json
// @Produce json
// @Param id path int true "Note ID" minimum(1)
// @Param input body core.NoteUpdate true "Fields to change"
// @Success 200 {object} core.Note
// @Failure 400 {object} Error
// @Failure 401 {object} Error
// @Failure 404 {object} Error
// @Failure 500 {object} Error
// @Security BearerAuth
// @Router /notes/{id} [patch]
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
		fail(w, err)
		return
	}
	JSON(w, 200, n)
}

// Delete godoc
// @Summary Delete a note
// @Description Remove the note and return an empty response body.
// @ID deleteNote
// @Tags notes
// @Accept json
// @Produce json
// @Param id path int true "Note ID" minimum(1)
// @Success 204 "No Content"
// @Failure 400 {object} Error
// @Failure 401 {object} Error
// @Failure 404 {object} Error
// @Failure 500 {object} Error
// @Security BearerAuth
// @Router /notes/{id} [delete]
func (h Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := identifier(w, r)
	if !ok {
		return
	}
	if err := h.Service.Delete(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(204)
}
