package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/Vln4ik/tip-practices/pz16/internal/core"
	"github.com/Vln4ik/tip-practices/pz16/internal/core/service"
	"github.com/Vln4ik/tip-practices/pz16/internal/db"
	httpx "github.com/Vln4ik/tip-practices/pz16/internal/http"
	"github.com/Vln4ik/tip-practices/pz16/internal/repo"
	_ "github.com/lib/pq"
	pg "github.com/testcontainers/testcontainers-go/modules/postgres"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

var dsn string

func runSuite(m *testing.M) int {
	dsn = os.Getenv("DB_DSN")
	if dsn != "" && os.Getenv("INTEGRATION_MODE") != "testcontainers" {
		fmt.Println("infrastructure=compose/external")
		return m.Run()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	c, e := pg.Run(ctx, "postgres:16-alpine", pg.WithDatabase("notes_test"), pg.WithUsername("course"), pg.WithPassword("local-demo"), pg.BasicWaitStrategies())
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		return 1
	}
	dsn, e = c.ConnectionString(ctx, "sslmode=disable")
	status := 1
	if e == nil {
		fmt.Println("infrastructure=testcontainers PostgreSQL 16")
		status = m.Run()
	} else {
		fmt.Fprintln(os.Stderr, e)
	}
	stop, done := context.WithTimeout(context.Background(), 20*time.Second)
	defer done()
	if e = c.Terminate(stop); e != nil {
		fmt.Fprintln(os.Stderr, e)
		return 1
	}
	return status
}
func TestMain(m *testing.M) { os.Exit(runSuite(m)) }

type fixture struct {
	db     *sql.DB
	server *httptest.Server
	client *http.Client
}

func setup(t *testing.T) *fixture {
	t.Helper()
	return setupWithLogger(t, log.Default())
}

func setupWithLogger(t *testing.T, logger *log.Logger) *fixture {
	t.Helper()
	admin, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { admin.Close() })
	var nonce [12]byte
	if _, e = rand.Read(nonce[:]); e != nil {
		t.Fatal(e)
	}
	schema := "pz16_" + hex.EncodeToString(nonce[:])
	if _, e = admin.Exec("CREATE SCHEMA " + schema); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if _, e := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); e != nil {
			t.Error(e)
		}
	})
	u, e := url.Parse(dsn)
	if e != nil {
		t.Fatal(e)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	d, e := sql.Open("postgres", u.String())
	if e != nil {
		t.Fatal(e)
	}
	d.SetMaxOpenConns(4)
	t.Cleanup(func() { d.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if e = db.Migrate(ctx, d); e != nil {
		t.Fatal(e)
	}
	srv := httptest.NewServer(httpx.NewRouter(service.Service{Repo: repo.Postgres{DB: d}}, logger))
	t.Cleanup(srv.Close)
	return &fixture{d, srv, &http.Client{Timeout: 5 * time.Second}}
}
func (f *fixture) call(t *testing.T, method, path, body string, status int, out any) http.Header {
	t.Helper()
	req, e := http.NewRequest(method, f.server.URL+path, strings.NewReader(body))
	if e != nil {
		t.Fatal(e)
	}
	req.Header.Set("Content-Type", "application/json")
	res, e := f.client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	raw, e := io.ReadAll(res.Body)
	if e != nil {
		t.Fatal(e)
	}
	if res.StatusCode != status {
		t.Fatalf("%s %s: %d %s", method, path, res.StatusCode, raw)
	}
	if status == 204 {
		if len(raw) != 0 {
			t.Error("nonempty 204")
		}
	} else if !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
		t.Fatal(res.Header)
	}
	if out != nil {
		if e = json.Unmarshal(raw, out); e != nil {
			t.Fatal(e)
		}
	}
	return res.Header
}
func TestCRUDAndDatabase(t *testing.T) {
	t.Parallel()
	f := setup(t)
	var n core.Note
	h := f.call(t, "POST", "/notes", `{"title":" Hello ","content":"One"}`, 201, &n)
	path := fmt.Sprintf("/notes/%d", n.ID)
	if n.ID < 1 || n.Title != "Hello" || h.Get("Location") != path || n.CreatedAt.IsZero() {
		t.Fatal(n, h)
	}
	var dbTitle string
	if e := f.db.QueryRow("SELECT title FROM notes WHERE id=$1", n.ID).Scan(&dbTitle); e != nil || dbTitle != n.Title {
		t.Fatal(dbTitle, e)
	}
	var got core.Note
	f.call(t, "GET", path, "", 200, &got)
	if !reflect.DeepEqual(got, n) {
		t.Fatal(got, n)
	}
	f.call(t, "PATCH", path, `{"content":"Two"}`, 200, &got)
	if got.Content != "Two" || got.Title != n.Title || got.UpdatedAt == nil || !got.UpdatedAt.After(n.CreatedAt) {
		t.Fatal(got)
	}
	var val string
	if e := f.db.QueryRow("SELECT content FROM notes WHERE id=$1", n.ID).Scan(&val); e != nil || val != "Two" {
		t.Fatal(val, e)
	}
	f.call(t, "DELETE", path, "", 204, nil)
	f.call(t, "GET", path, "", 404, nil)
	var count int
	if e := f.db.QueryRow("SELECT count(*) FROM notes").Scan(&count); e != nil || count != 0 {
		t.Fatal(count, e)
	}
}
func TestValidation(t *testing.T) {
	t.Parallel()
	f := setup(t)
	for _, c := range []struct {
		m, p, b string
		status  int
	}{{"POST", "/notes", "{", 400}, {"POST", "/notes", `{"title":" "}`, 400}, {"PATCH", "/notes/9", "{}", 400}, {"GET", "/notes/no-id", "", 400}, {"GET", "/notes/999", "", 404}, {"DELETE", "/notes/999", "", 404}, {"GET", "/notes?page=-1", "", 400}} {
		var e map[string]string
		f.call(t, c.m, c.p, c.b, c.status, &e)
		if e["error"] == "" {
			t.Fatal(e)
		}
	}
}
func TestFilterPagesAndSeed(t *testing.T) {
	t.Parallel()
	f := setup(t)
	sqlBytes, e := os.ReadFile("../testdata/fixtures/notes.sql")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.db.Exec(string(sqlBytes)); e != nil {
		t.Fatal(e)
	}
	var rows []core.Note
	h := f.call(t, "GET", "/notes?q=go&page=1&limit=1", "", 200, &rows)
	if len(rows) != 1 || rows[0].Title != "GO Three" || h.Get("X-Total-Count") != "2" {
		t.Fatal(rows, h)
	}
	f.call(t, "GET", "/notes?q=go&page=2&limit=1", "", 200, &rows)
	if len(rows) != 1 || rows[0].Title != "Go One" {
		t.Fatal(rows)
	}
	f.call(t, "GET", "/notes?q=go&page=3&limit=1", "", 200, &rows)
	if rows == nil || len(rows) != 0 {
		t.Fatal(rows)
	}
}

type logLines chan string

func (lines logLines) Write(data []byte) (int, error) {
	lines <- strings.TrimSpace(string(data))
	return len(data), nil
}

func TestTransactionRollbackAndMigration(t *testing.T) {
	t.Parallel()
	lines := make(logLines, 1)
	f := setupWithLogger(t, log.New(lines, "", 0))
	tx, e := f.db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	if _, e = tx.Exec("INSERT INTO notes(title) VALUES($1)", "Pending"); e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec("INSERT INTO notes(title) VALUES('')"); e == nil {
		t.Fatal("expected constraint error")
	}
	if e = tx.Rollback(); e != nil {
		t.Fatal(e)
	}
	var rows []core.Note
	f.call(t, "GET", "/notes", "", 200, &rows)
	if len(rows) != 0 {
		t.Fatal(rows)
	}
	var n core.Note
	f.call(t, "POST", "/notes", `{"title":"Survivor"}`, 201, &n)
	if e = db.Migrate(context.Background(), f.db); e != nil {
		t.Fatal(e)
	}
	f.call(t, "GET", fmt.Sprintf("/notes/%d", n.ID), "", 200, nil)

	if _, err := f.db.Exec("ALTER TABLE notes ADD CONSTRAINT confirmed_title CHECK (title <> 'Log check')"); err != nil {
		t.Fatal(err)
	}
	var reply map[string]string
	f.call(t, "POST", "/notes", `{"title":"Log check"}`, 500, &reply)
	if len(reply) != 1 || reply["error"] != "internal_error" {
		t.Fatalf("unexpected client error response: %v", reply)
	}
	select {
	case line := <-lines:
		if line != "operation=notes.create sqlstate=23514" {
			t.Fatalf("unexpected server diagnostic: %s", line)
		}
		t.Log(line)
	default:
		t.Fatal("missing server diagnostic")
	}
}
func TestConcurrentPartialWrites(t *testing.T) {
	t.Parallel()
	f := setup(t)
	var n core.Note
	f.call(t, "POST", "/notes", `{"title":"Before"}`, 201, &n)
	path := fmt.Sprintf("/notes/%d", n.ID)
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, body := range []string{`{"title":"After"}`, `{"content":"New"}`} {
		wg.Add(1)
		go func(b string) {
			defer wg.Done()
			<-start
			req, e := http.NewRequest("PATCH", f.server.URL+path, bytes.NewBufferString(b))
			if e != nil {
				errs <- e
				return
			}
			req.Header.Set("Content-Type", "application/json")
			r, e := f.client.Do(req)
			if e != nil {
				errs <- e
				return
			}
			io.Copy(io.Discard, r.Body)
			r.Body.Close()
			if r.StatusCode != 200 {
				errs <- fmt.Errorf("PATCH HTTP %d", r.StatusCode)
			}
		}(body)
	}
	close(start)
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	f.call(t, "GET", path, "", 200, &n)
	if n.Title != "After" || n.Content != "New" {
		t.Fatal(n)
	}
}
