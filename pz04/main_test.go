package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/pz4-todo/internal/task"
)

func fixture(t *testing.T, dst io.Writer) http.Handler {
	t.Helper()
	repo, err := task.OpenRepo(filepath.Join(t.TempDir(), "tasks.json"))
	if err != nil {
		t.Fatal(err)
	}
	return newRouter(repo, log.New(dst, "", 0))
}

func call(r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, r *httptest.ResponseRecorder, status int) T {
	t.Helper()
	if r.Code != status || r.Header().Get("Content-Type") != "application/json; charset=utf-8" || r.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("want JSON %d with CORS; got %d %v %q", status, r.Code, r.Header(), r.Body.String())
	}
	var v T
	if err := json.Unmarshal(r.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func checkError(t *testing.T, r *httptest.ResponseRecorder, status int) {
	t.Helper()
	body := decode[map[string]string](t, r, status)
	if len(body) != 1 || body["error"] == "" {
		t.Fatalf("invalid error: %v", body)
	}
}

func TestFiveCRUDOperationsAcrossRoutes(t *testing.T) {
	r := fixture(t, io.Discard)
	health := call(r, "GET", "/health", "")
	if health.Code != 200 || health.Body.String() != "OK" {
		t.Fatalf("unexpected health: %d %q", health.Code, health.Body.String())
	}
	created := call(r, "POST", "/api/tasks", `{"title":"  Выучить chi  "}`)
	first := decode[task.Task](t, created, 201)
	if first.ID != 1 || first.Title != "Выучить chi" || first.Done || first.CreatedAt.IsZero() ||
		first.CreatedAt != first.UpdatedAt || created.Header().Get("Location") != "/api/tasks/1" {
		t.Fatalf("unexpected creation: %+v %v", first, created.Header())
	}
	if got := decode[task.Task](t, call(r, "GET", "/api/v1/tasks/1", ""), 200); got != first {
		t.Fatal("versioned GET differs")
	}
	update := `{"title":"Выучить chi глубже","done":true}`
	changed := decode[task.Task](t, call(r, "PUT", "/api/v1/tasks/1", update), 200)
	if changed.ID != first.ID || changed.Title != "Выучить chi глубже" || !changed.Done ||
		changed.CreatedAt != first.CreatedAt || changed.UpdatedAt.Before(first.UpdatedAt) {
		t.Fatalf("unexpected update: %+v", changed)
	}
	if repeated := decode[task.Task](t, call(r, "PUT", "/api/tasks/1", update), 200); repeated != changed {
		t.Fatal("repeated PUT changed the resource")
	}
	for _, base := range []string{"/api/tasks", "/tasks", "/api/v1/tasks/"} {
		got := decode[[]task.Task](t, call(r, "GET", base, ""), 200)
		if !reflect.DeepEqual(got, []task.Task{changed}) {
			t.Fatalf("%s returned %+v", base, got)
		}
	}
	undone := decode[task.Task](t, call(r, "PUT", "/tasks/1", `{"title":"Повторить"}`), 200)
	if undone.Done || undone.Title != "Повторить" {
		t.Fatal("PUT did not replace editable fields")
	}
	deletion := call(r, "DELETE", "/api/tasks/1", "")
	if deletion.Code != 204 || deletion.Body.Len() != 0 || deletion.Header().Get("Content-Type") != "" {
		t.Fatal("expected empty 204")
	}
	checkError(t, call(r, "GET", "/api/v1/tasks/1", ""), 404)
	checkError(t, call(r, "DELETE", "/tasks/1", ""), 404)
	next := call(r, "POST", "/api/v1/tasks/", `{"title":"Следующая"}`)
	if decode[task.Task](t, next, 201).ID != 2 || next.Header().Get("Location") != "/api/v1/tasks/2" {
		t.Fatalf("id or versioned Location mismatch")
	}
}

func TestFilterBeforePagination(t *testing.T) {
	r := fixture(t, io.Discard)
	for i := 1; i <= 13; i++ {
		created := decode[task.Task](t, call(r, "POST", "/api/tasks", fmt.Sprintf(`{"title":"Task %02d"}`, i)), 201)
		if i%2 == 0 {
			decode[task.Task](t, call(r, "PUT", "/api/tasks/"+strconv.Itoa(i), fmt.Sprintf(`{"title":%q,"done":true}`, created.Title)), 200)
		}
	}
	for _, tc := range []struct {
		query string
		total int
		ids   []int64
	}{
		{"", 13, []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}},
		{"?page=2&limit=3", 13, []int64{4, 5, 6}},
		{"?done=true&page=2&limit=2", 6, []int64{6, 8}},
		{"?done=false&page=3&limit=3", 7, []int64{13}},
		{"?page=10&limit=5", 13, []int64{}},
		{"?page=" + strconv.Itoa(int(^uint(0)>>1)) + "&limit=10", 13, []int64{}},
	} {
		res := call(r, "GET", "/tasks"+tc.query, "")
		tasks := decode[[]task.Task](t, res, 200)
		var ids []int64
		for _, v := range tasks {
			ids = append(ids, v.ID)
		}
		if tasks == nil || !slices.Equal(ids, tc.ids) || res.Header().Get("X-Total-Count") != strconv.Itoa(tc.total) {
			t.Fatalf("%s: got %v, total %s", tc.query, ids, res.Header().Get("X-Total-Count"))
		}
	}
}

func TestInputValidation(t *testing.T) {
	r := fixture(t, io.Discard)
	for _, size := range []int{2, 3, 100, 101} {
		value := strings.Repeat("я", size)
		body, _ := json.Marshal(map[string]string{"title": value})
		want := 201
		if size < 3 || size > 100 {
			want = 400
		}
		res := call(r, "POST", "/api/tasks", string(body))
		if want == 400 {
			checkError(t, res, 400)
			continue
		}
		if got := decode[task.Task](t, res, 201); got.Title != value {
			t.Fatalf("size %d: incorrect stored title", size)
		}
	}
	for _, body := range []string{"", "null", "{}", `{"title":"  "}`, `{"title":2}`, "{",
		`{"title":"Valid"} {}`, `{"title":"Valid","unknown":5}`} {
		checkError(t, call(r, "POST", "/api/tasks", body), 400)
	}
	for _, body := range []string{`{"title":"Да","done":true}`, `{"title":"Valid","done":"true"}`, `{"title":"Valid","done":null}`} {
		checkError(t, call(r, "PUT", "/api/tasks/1", body), 400)
	}
	if got := decode[task.Task](t, call(r, "GET", "/api/tasks/1", ""), 200); got.Title != "яяя" || got.Done {
		t.Fatal("failed PUT changed the task")
	}
	for _, q := range []string{"?page=0", "?limit=-1", "?page=text", "?done=yes", "?done=", "?done=true&done=false", "?limit=2&limit=3"} {
		checkError(t, call(r, "GET", "/api/tasks"+q, ""), 400)
	}
	for _, id := range []string{"abc", "0", "-1", "9223372036854775808"} {
		checkError(t, call(r, "GET", "/api/tasks/"+id, ""), 400)
	}
	checkError(t, call(r, "GET", "/api/tasks/9999", ""), 404)
	checkError(t, call(r, "GET", "/unknown", ""), 404)
	checkError(t, call(r, "PUT", "/api/tasks/9999", `{"title":"Valid","done":true}`), 404)
	req := httptest.NewRequest("POST", "/api/tasks", strings.NewReader(`{"title":"Valid"}`))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	checkError(t, rec, 415)
	checkError(t, call(r, "POST", "/api/tasks", `{"title":"`+strings.Repeat("x", 64<<10)+`"}`), 413)
}

func TestCORSAndLogging(t *testing.T) {
	var buf bytes.Buffer
	r := fixture(t, &buf)
	call(r, "GET", "/health", "")
	decode[task.Task](t, call(r, "POST", "/api/tasks", `{"title":"Valid"}`), 201)
	req := httptest.NewRequest("OPTIONS", "/api/v1/tasks/1", nil)
	req.Header.Set("Origin", "https://example.org")
	req.Header.Set("Access-Control-Request-Method", "PUT")
	req.Header.Set("Access-Control-Request-Headers", "content-type")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != 204 || rec.Body.Len() != 0 || rec.Header().Get("Access-Control-Allow-Origin") != "*" ||
		!strings.Contains(rec.Header().Get("Access-Control-Allow-Methods"), "PUT") ||
		!strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "Content-Type") {
		t.Fatalf("bad preflight: %d %v", rec.Code, rec.Header())
	}
	bad := call(r, "PATCH", "/api/v1/tasks/1", "")
	checkError(t, bad, 405)
	for _, method := range []string{"GET", "PUT", "DELETE", "OPTIONS"} {
		if !slices.Contains(strings.Split(bad.Header().Get("Allow"), ", "), method) {
			t.Fatalf("Allow omits %s: %v", method, bad.Header())
		}
	}
	logs := strings.Split(strings.TrimSpace(buf.String()), "\n")
	prefixes := []string{`method=GET path="/health" status=200 duration=`, `method=POST path="/api/tasks" status=201 duration=`,
		`method=OPTIONS path="/api/v1/tasks/1" status=204 duration=`, `method=PATCH path="/api/v1/tasks/1" status=405 duration=`}
	if len(logs) != len(prefixes) {
		t.Fatalf("unexpected log count: %s", buf.String())
	}
	for i, prefix := range prefixes {
		rest, ok := strings.CutPrefix(logs[i], prefix)
		if d, err := time.ParseDuration(rest); !ok || err != nil || d < 0 {
			t.Fatalf("bad log line: %s", logs[i])
		}
	}
}

func TestStorageFailureIsJSON500(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "data")
	repo, err := task.OpenRepo(filepath.Join(parent, "tasks.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(parent, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	r := newRouter(repo, log.New(io.Discard, "", 0))
	res := call(r, "POST", "/api/tasks", `{"title":"Valid"}`)
	body := decode[map[string]string](t, res, 500)
	if body["error"] != "could not save task data" || len(repo.List(nil)) != 0 {
		t.Fatalf("unexpected response or state after a save failure: %v", body)
	}
}
