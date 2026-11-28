package notes

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type Handler struct{ repo *Repo }

func NewHandler(r *Repo) *Handler { return &Handler{repo: r} }

func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ctx, cancel := context.WithTimeout(req.Context(), 5*time.Second)
			defer cancel()
			next.ServeHTTP(w, req.WithContext(ctx))
		})
	})
	r.Post("/", h.create)
	r.Get("/", h.list)
	r.Get("/stats", h.stats)
	r.Get("/{id}", h.get)
	r.Patch("/{id}", h.patch)
	r.Delete("/{id}", h.remove)
	return r
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func failure(w http.ResponseWriter, code int, message string) {
	writeJSON(w, code, map[string]string{"error": message})
}

func repoError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		failure(w, 404, ErrNotFound.Error())
	case errors.Is(err, ErrConflict):
		failure(w, 409, ErrConflict.Error())
	case errors.Is(err, ErrTitle), errors.Is(err, ErrEmptyPatch):
		failure(w, 400, err.Error())
	case errors.Is(err, context.DeadlineExceeded), mongo.IsTimeout(err), mongo.IsNetworkError(err):
		failure(w, 503, "database_unavailable")
	default:
		failure(w, 500, "database_error")
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if header := r.Header.Get("Content-Type"); header != "" {
		typ, _, err := mime.ParseMediaType(header)
		if err != nil || typ != "application/json" {
			failure(w, 415, "expected_application_json")
			return false
		}
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	err := dec.Decode(dst)
	if err == nil {
		err = dec.Decode(new(json.RawMessage))
		if err == io.EOF {
			return true
		}
	}
	var big *http.MaxBytesError
	if errors.As(err, &big) {
		failure(w, 413, "body_too_large")
	} else {
		failure(w, 400, "invalid_json")
	}
	return false
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title     string     `json:"title"`
		Content   string     `json:"content"`
		ExpiresAt *time.Time `json:"expiresAt"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	n, err := h.repo.Create(r.Context(), in.Title, in.Content, in.ExpiresAt)
	if err != nil {
		repoError(w, err)
		return
	}
	w.Header().Set("Location", "/api/v1/notes/"+n.ID.Hex())
	writeJSON(w, 201, n)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	n, err := h.repo.ByID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		repoError(w, err)
		return
	}
	writeJSON(w, 200, n)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		failure(w, 400, "invalid_query")
		return
	}
	limit, _ := strconv.ParseInt(query.Get("limit"), 10, 64)
	skip, skipErr := strconv.ParseInt(query.Get("skip"), 10, 64)
	if skipErr != nil {
		skip = 0
	}
	p := ListOptions{Query: query.Get("q"), Limit: limit, Skip: skip, Cursor: query.Has("after")}
	if p.Cursor {
		if len(query["after"]) != 1 || p.Skip > 0 {
			failure(w, 400, "invalid_cursor_parameters")
			return
		}
		if raw := query.Get("after"); raw != "" {
			id, err := primitive.ObjectIDFromHex(raw)
			if err != nil {
				failure(w, 400, "invalid_cursor")
				return
			}
			p.After = &id
		}
	}
	items, next, err := h.repo.List(r.Context(), p)
	if err != nil {
		repoError(w, err)
		return
	}
	if next != "" {
		w.Header().Set("X-Next-Cursor", next)
	}
	writeJSON(w, 200, items)
}

// A missing field and an explicit JSON null have different PATCH semantics.
type patchField[T any] struct {
	present bool
	value   *T
}

func (f *patchField[T]) UnmarshalJSON(data []byte) error {
	f.present = true
	return json.Unmarshal(data, &f.value)
}

func (h *Handler) patch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title     patchField[string]    `json:"title"`
		Content   patchField[string]    `json:"content"`
		ExpiresAt patchField[time.Time] `json:"expiresAt"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if (in.Title.present && in.Title.value == nil) || (in.Content.present && in.Content.value == nil) {
		failure(w, 400, "expected_string")
		return
	}
	n, err := h.repo.Update(r.Context(), chi.URLParam(r, "id"), Changes{
		Title: in.Title.value, Content: in.Content.value, SetExpiry: in.ExpiresAt.present, ExpiresAt: in.ExpiresAt.value,
	})
	if err != nil {
		repoError(w, err)
		return
	}
	writeJSON(w, 200, n)
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	if err := h.repo.Delete(r.Context(), chi.URLParam(r, "id")); err != nil {
		repoError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) stats(w http.ResponseWriter, r *http.Request) {
	s, err := h.repo.Statistics(r.Context())
	if err != nil {
		repoError(w, err)
		return
	}
	writeJSON(w, 200, s)
}
