package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"example.com/pz3-http/internal/storage"
)

func fixture() http.Handler {
	return NewHandler(storage.NewMemoryStore(), log.New(io.Discard, "", 0))
}

func call(h http.Handler, method, target, body, mediaType string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if mediaType != "" {
		req.Header.Set("Content-Type", mediaType)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, code int) T {
	t.Helper()
	if rec.Code != code || rec.Header().Get("Content-Type") != "application/json" ||
		rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("expected JSON %d and CORS, got %d %v, body %q", code, rec.Code, rec.Header(), rec.Body.String())
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func checkError(t *testing.T, rec *httptest.ResponseRecorder, code int) {
	t.Helper()
	e := decode[map[string]string](t, rec, code)
	if len(e) != 1 || e["error"] == "" {
		t.Fatalf("expected one non-empty error field, got %v", e)
	}
}

func TestTaskLifecycle(t *testing.T) {
	h := fixture()
	empty := decode[[]storage.Task](t, call(h, "GET", "/tasks", "", ""), 200)
	if empty == nil || len(empty) != 0 {
		t.Fatalf("expected empty JSON array, got %#v", empty)
	}
	first := call(h, "POST", "/tasks", `{"title":"  Купить молоко  "}`, "application/json; charset=utf-8")
	milk := decode[storage.Task](t, first, 201)
	if milk != (storage.Task{ID: 1, Title: "Купить молоко"}) || first.Header().Get("Location") != "/tasks/1" {
		t.Fatalf("invalid created task or location: %+v %v", milk, first.Header())
	}
	second := decode[storage.Task](t, call(h, "POST", "/tasks", `{"title":"Сдать отчёт"}`, "application/json"), 201)
	all := decode[[]storage.Task](t, call(h, "GET", "/tasks", "", ""), 200)
	if !reflect.DeepEqual(all, []storage.Task{milk, second}) {
		t.Fatalf("unexpected order or content: %+v", all)
	}
	filtered := decode[[]storage.Task](t, call(h, "GET", "/tasks?q="+url.QueryEscape(" МОЛОКО "), "", ""), 200)
	if !reflect.DeepEqual(filtered, []storage.Task{milk}) {
		t.Fatalf("unexpected filter result: %+v", filtered)
	}
	noMatch := decode[[]storage.Task](t, call(h, "GET", "/tasks?q=zzz", "", ""), 200)
	if noMatch == nil || len(noMatch) != 0 {
		t.Fatalf("no matches must give []: %#v", noMatch)
	}
	for _, done := range []bool{true, true, false} {
		payload, err := json.Marshal(map[string]bool{"done": done})
		if err != nil {
			t.Fatal(err)
		}
		updated := decode[storage.Task](t, call(h, "PATCH", "/tasks/1", string(payload), "application/json"), 200)
		got := decode[storage.Task](t, call(h, "GET", "/tasks/1", "", ""), 200)
		if got != updated || got != (storage.Task{ID: milk.ID, Title: milk.Title, Done: done}) {
			t.Fatalf("PATCH not reflected in GET: %+v %+v", updated, got)
		}
	}
	d := call(h, "DELETE", "/tasks/1", "", "")
	if d.Code != 204 || d.Body.Len() != 0 || d.Header().Get("Content-Type") != "" {
		t.Fatalf("expected 204 without a body: %d %v %q", d.Code, d.Header(), d.Body.String())
	}
	checkError(t, call(h, "GET", "/tasks/1", "", ""), 404)
	checkError(t, call(h, "DELETE", "/tasks/1", "", ""), 404)
	third := decode[storage.Task](t, call(h, "POST", "/tasks", `{"title":"Третья"}`, ""), 201)
	if third.ID != 3 {
		t.Fatalf("expected next ID 3, got %d", third.ID)
	}
}

func TestCreateValidation(t *testing.T) {
	for _, tc := range []struct {
		name, body, mediaType string
		want                  int
	}{
		{"missing", "{}", "application/json", 400},
		{"null-field", `{"title":null}`, "application/json", 400},
		{"wrong-field-type", `{"title":5}`, "application/json", 400},
		{"empty-body", "", "application/json", 400},
		{"invalid-json", "{", "application/json", 400},
		{"second-object", `{"title":"ok!"} {}`, "application/json", 400},
		{"unknown-field", `{"title":"ok!","done":true}`, "application/json", 400},
		{"wrong-content-type", `{"title":"ok!"}`, "text/plain", 400},
		{"blank", `{"title":"   "}`, "application/json", 422},
		{"two-unicode-characters", `{"title":"ёж"}`, "application/json", 422},
		{"three-unicode-characters", `{"title":"🦊ёж"}`, "application/json", 201},
		{"140-unicode-characters", `{"title":"` + strings.Repeat("я", 140) + `"}`, "application/json", 201},
		{"141-unicode-characters", `{"title":"` + strings.Repeat("я", 141) + `"}`, "application/json", 422},
		{"body-limit", `{"title":"` + strings.Repeat("x", 64<<10) + `"}`, "application/json", 413},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := fixture()
			rec := call(h, "POST", "/tasks", tc.body, tc.mediaType)
			if tc.want == 201 {
				created := decode[storage.Task](t, rec, 201)
				if created.ID != 1 || created.Done {
					t.Fatalf("unexpected task: %+v", created)
				}
				return
			}
			checkError(t, rec, tc.want)
			list := decode[[]storage.Task](t, call(h, "GET", "/tasks", "", ""), 200)
			if len(list) != 0 {
				t.Fatal("invalid input modified the store")
			}
		})
	}
}

func TestPathAndPatchErrors(t *testing.T) {
	h := fixture()
	decode[storage.Task](t, call(h, "POST", "/tasks", `{"title":"task"}`, ""), 201)
	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{"GET", "/tasks/abc", "", 400}, {"GET", "/tasks/0", "", 400},
		{"GET", "/tasks/-1", "", 400}, {"GET", "/tasks/9999", "", 404},
		{"GET", "/tasks/9223372036854775808", "", 400}, {"GET", "/tasks/1/extra", "", 404},
		{"GET", "/unknown", "", 404}, {"PATCH", "/tasks/1", "{}", 400},
		{"PATCH", "/tasks/1", `{"done":null}`, 400}, {"PATCH", "/tasks/1", `{"done":"true"}`, 400},
		{"PATCH", "/tasks/9999", `{"done":true}`, 404},
	} {
		checkError(t, call(h, tc.method, tc.path, tc.body, "application/json"), tc.want)
	}
	unchanged := decode[storage.Task](t, call(h, "GET", "/tasks/1", "", ""), 200)
	if unchanged.Done {
		t.Fatal("rejected PATCH changed the flag")
	}
	r := call(h, "PUT", "/tasks/1", "", "")
	checkError(t, r, 405)
	if r.Header().Get("Allow") != "DELETE, GET, OPTIONS, PATCH" {
		t.Fatalf("incorrect Allow: %v", r.Header())
	}
}

func TestCORSAndAccessLog(t *testing.T) {
	var logs bytes.Buffer
	h := NewHandler(storage.NewMemoryStore(), log.New(&logs, "", 0))
	health := decode[map[string]string](t, call(h, "GET", "/health", "", ""), 200)
	if !reflect.DeepEqual(health, map[string]string{"status": "ok"}) {
		t.Fatalf("unexpected health: %v", health)
	}
	req := httptest.NewRequest("OPTIONS", "/tasks/1", nil)
	req.Header.Set("Origin", "https://example.org")
	req.Header.Set("Access-Control-Request-Method", "PATCH")
	req.Header.Set("Access-Control-Request-Headers", "content-type")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 204 || rec.Body.Len() != 0 || rec.Header().Get("Access-Control-Allow-Origin") != "*" ||
		rec.Header().Get("Access-Control-Allow-Methods") != "DELETE, GET, OPTIONS, PATCH" ||
		rec.Header().Get("Access-Control-Allow-Headers") != "Content-Type" {
		t.Fatalf("invalid preflight: %d %v", rec.Code, rec.Header())
	}
	checkError(t, call(h, "POST", "/tasks", `{"title":"я"}`, "application/json"), 422)
	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	want := []string{`method=GET path="/health" status=200 duration=`,
		`method=OPTIONS path="/tasks/1" status=204 duration=`, `method=POST path="/tasks" status=422 duration=`}
	if len(lines) != len(want) {
		t.Fatalf("unexpected log: %s", logs.String())
	}
	for i, prefix := range want {
		dur, ok := strings.CutPrefix(lines[i], prefix)
		elapsed, err := time.ParseDuration(dur)
		if !ok || err != nil || elapsed < 0 {
			t.Fatalf("invalid log line: %q", lines[i])
		}
	}
}
