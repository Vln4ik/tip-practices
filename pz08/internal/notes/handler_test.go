package notes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestHTTPValidationAndStatuses(t *testing.T) {
	repo := testRepo(t)
	r := chi.NewRouter()
	r.Mount("/api/v1/notes", NewHandler(repo).Routes())
	call := func(method, suffix, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/notes"+suffix, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: want %d, got %d %s", method, suffix, want, w.Code, w.Body.String())
		}
		return w
	}
	if w := call("GET", "", "", 200); w.Body.String() != "[]\n" {
		t.Fatal(w.Body.String())
	}
	call("POST", "", `{"title":"  "}`, 400)
	call("POST", "", `{"title":"x","extra":true}`, 400)
	call("POST", "", `{"title":"x","expiresAt":"yesterday"}`, 400)
	w := call("POST", "", `{"title":"First note","content":"Hello Mongo!"}`, 201)
	location := strings.TrimPrefix(w.Header().Get("Location"), "/api/v1/notes")
	if len(location) != 25 {
		t.Fatal(location)
	}
	call("GET", location, "", 200)
	call("PATCH", location, "{}", 400)
	call("PATCH", location, `{"content":null}`, 400)
	call("PATCH", location, `{"content":""}`, 200)
	call("POST", "", `{"title":"First note"}`, 409)
	call("GET", "?after=abc", "", 400)
	call("GET", "?after=&skip=1", "", 400)
	call("GET", "/bad-id", "", 404)
	call("PATCH", "/bad-id", `{"content":"x"}`, 404)
	call("DELETE", "/bad-id", "", 404)
	if w := call(http.MethodDelete, location, "", 204); w.Body.Len() != 0 {
		t.Fatal("DELETE must not have a body")
	}
	call("GET", location, "", 404)
}
