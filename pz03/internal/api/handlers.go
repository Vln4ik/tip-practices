package api

import (
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"example.com/pz3-http/internal/storage"
)

type handlers struct{ store *storage.MemoryStore }

func NewHandler(store *storage.MemoryStore, logger *log.Logger) http.Handler {
	h := handlers{store: store}
	mux := http.NewServeMux()
	mux.Handle("/health", resource(map[string]http.HandlerFunc{http.MethodGet: health}))
	mux.Handle("/tasks", resource(map[string]http.HandlerFunc{
		http.MethodGet: h.list, http.MethodPost: h.create,
	}))
	mux.Handle("/tasks/", resource(map[string]http.HandlerFunc{
		http.MethodGet: withID(h.get), http.MethodPatch: withID(h.patch), http.MethodDelete: withID(h.remove),
	}))
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		writeError(w, http.StatusNotFound, "route not found")
	})
	return logging(mux, logger)
}

// Derive Allow and CORS from the same method table. Works with Go 1.21 ServeMux.
func resource(actions map[string]http.HandlerFunc) http.Handler {
	names := []string{http.MethodOptions}
	for method := range actions {
		names = append(names, method)
	}
	sort.Strings(names)
	allowed := strings.Join(names, ", ")
	return cors(allowed, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if action := actions[r.Method]; action != nil {
			action(w, r)
			return
		}
		w.Header().Set("Allow", allowed)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}))
}

func withID(action func(http.ResponseWriter, *http.Request, int64)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		part := strings.TrimPrefix(r.URL.Path, "/tasks/")
		if part == "" || strings.Contains(part, "/") {
			writeError(w, http.StatusNotFound, "route not found")
			return
		}
		id, err := strconv.ParseUint(part, 10, 63)
		if err != nil || id == 0 {
			writeError(w, http.StatusBadRequest, "invalid id")
			return
		}
		action(w, r, int64(id))
	}
}

func health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h handlers) list(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.store.List(r.URL.Query().Get("q")))
}

func (h handlers) create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title *string `json:"title"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.Title == nil {
		writeError(w, http.StatusBadRequest, "title is required")
		return
	}
	title := strings.TrimSpace(*req.Title)
	if n := utf8.RuneCountInString(title); n < 3 || n > 140 {
		writeError(w, http.StatusUnprocessableEntity, "title must contain 3 to 140 characters")
		return
	}
	t := h.store.Create(title)
	w.Header().Set("Location", "/tasks/"+strconv.FormatInt(t.ID, 10))
	writeJSON(w, http.StatusCreated, t)
}

func (h handlers) get(w http.ResponseWriter, _ *http.Request, id int64) {
	t, ok := h.store.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "task not found")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h handlers) patch(w http.ResponseWriter, r *http.Request, id int64) {
	var req struct {
		Done *bool `json:"done"` // false is a valid update; a missing field is an error
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.Done == nil {
		writeError(w, http.StatusBadRequest, "done is required")
		return
	}
	t, ok := h.store.SetDone(id, *req.Done)
	if !ok {
		writeError(w, http.StatusNotFound, "task not found")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h handlers) remove(w http.ResponseWriter, _ *http.Request, id int64) {
	if !h.store.Delete(id) {
		writeError(w, http.StatusNotFound, "task not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
