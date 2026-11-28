package task

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
)

type Handler struct {
	repo *Repo
	log  *log.Logger
}

func NewHandler(repo *Repo, logger *log.Logger) *Handler {
	return &Handler{repo: repo, log: logger}
}

func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Post("/", h.create)
	r.Get("/{id}", h.get)
	r.Put("/{id}", h.update)
	r.Delete("/{id}", h.remove)
	return r
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		log.Printf("encode response: %v", err)
		status, body = http.StatusInternalServerError, []byte(`{"error":"internal error"}`)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if _, err := w.Write(append(body, '\n')); err != nil {
		log.Printf("write response: %v", err)
	}
}

// Error uses the same representation for route, input and storage errors.
func Error(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (h *Handler) repoError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrTitle):
		Error(w, http.StatusBadRequest, ErrTitle.Error())
	case errors.Is(err, ErrNotFound):
		Error(w, http.StatusNotFound, ErrNotFound.Error())
	default:
		h.log.Printf("request_id=%q task storage: %v", chimw.GetReqID(r.Context()), err)
		Error(w, http.StatusInternalServerError, "could not save task data")
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if header := r.Header.Get("Content-Type"); header != "" {
		if typ, _, err := mime.ParseMediaType(header); err != nil || typ != "application/json" {
			Error(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
			return false
		}
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	err := dec.Decode(dst)
	if err == nil {
		err = dec.Decode(new(json.RawMessage))
		if err == io.EOF {
			return true
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		Error(w, http.StatusRequestEntityTooLarge, "body exceeds 64 KiB")
	} else {
		Error(w, http.StatusBadRequest, "expected one valid JSON object with the documented fields")
	}
	return false
}

func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	n, err := strconv.ParseUint(chi.URLParam(r, "id"), 10, 63)
	if err != nil || n == 0 {
		Error(w, http.StatusBadRequest, "invalid id")
		return 0, false
	}
	return int64(n), true
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		Error(w, http.StatusBadRequest, "invalid query")
		return
	}
	page, ok := positiveParam(q, "page", 1)
	if !ok {
		Error(w, http.StatusBadRequest, "page must be a positive integer")
		return
	}
	limit, ok := positiveParam(q, "limit", 10)
	if !ok {
		Error(w, http.StatusBadRequest, "limit must be a positive integer")
		return
	}
	var done *bool
	if values, present := q["done"]; present {
		if len(values) != 1 || (values[0] != "true" && values[0] != "false") {
			Error(w, http.StatusBadRequest, "done must be true or false")
			return
		}
		v := values[0] == "true"
		done = &v
	}
	all := h.repo.List(done)
	w.Header().Set("X-Total-Count", strconv.Itoa(len(all)))
	// Check the page before multiplying; very large valid page numbers give [].
	if len(all) == 0 || page-1 > (len(all)-1)/limit {
		writeJSON(w, http.StatusOK, []Task{})
		return
	}
	start := (page - 1) * limit
	writeJSON(w, http.StatusOK, all[start:start+min(limit, len(all)-start)])
}

func positiveParam(q url.Values, name string, fallback int) (int, bool) {
	v, present := q[name]
	if !present {
		return fallback, true
	}
	if len(v) != 1 {
		return 0, false
	}
	n, err := strconv.Atoi(v[0])
	return n, err == nil && n > 0
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title string `json:"title"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	t, err := h.repo.Create(req.Title)
	if err != nil {
		h.repoError(w, r, err)
		return
	}
	w.Header().Set("Location", strings.TrimSuffix(r.URL.Path, "/")+"/"+strconv.FormatInt(t.ID, 10))
	writeJSON(w, http.StatusCreated, t)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	t, err := h.repo.Get(id)
	if err != nil {
		h.repoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	var req struct {
		Title string          `json:"title"`
		Done  json.RawMessage `json:"done"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	// For a full replacement an omitted flag takes its zero value, false.
	done := false
	switch string(req.Done) {
	case "", "false":
	case "true":
		done = true
	default:
		Error(w, http.StatusBadRequest, "done must be a boolean")
		return
	}
	t, err := h.repo.Update(id, req.Title, done)
	if err != nil {
		h.repoError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	if err := h.repo.Delete(id); err != nil {
		h.repoError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
