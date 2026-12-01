package httpapi_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Vln4ik/tip-practices/pz06/internal/db"
	httpapi "github.com/Vln4ik/tip-practices/pz06/internal/http"
	"github.com/Vln4ik/tip-practices/pz06/internal/models"
	"gorm.io/gorm"
)

// Each test owns its own PostgreSQL schema, including its tables and sequences.
func fixture(t *testing.T) (*gorm.DB, http.Handler) {
	t.Helper()
	dsn := os.Getenv("PZ6_TEST_DSN")
	if dsn == "" {
		t.Skip("run bash scripts/check.sh or set PZ6_TEST_DSN")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	admin, err := db.Connect(ctx, dsn, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	ap, _ := admin.DB()
	t.Cleanup(func() { ap.Close() })
	var suffix [12]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatal(err)
	}
	schema := "pz6_test_" + hex.EncodeToString(suffix[:])
	if err := admin.WithContext(ctx).Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		end, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := admin.WithContext(end).Exec("DROP SCHEMA " + schema + " CASCADE").Error; err != nil {
			t.Error(err)
		}
	})
	scoped := dsn + " search_path=" + schema
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		q.Set("search_path", schema)
		u.RawQuery = q.Encode()
		scoped = u.String()
	}
	d, err := db.Connect(ctx, scoped, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := d.DB()
	t.Cleanup(func() { pool.Close() })
	if err := db.Migrate(ctx, d); err != nil {
		t.Fatal(err)
	}
	return d, httpapi.BuildRouter(d)
}

func call(r http.Handler, method, path string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res := httptest.NewRecorder()
	r.ServeHTTP(res, req)
	return res
}

func decode[T any](t *testing.T, res *httptest.ResponseRecorder, want int) T {
	t.Helper()
	if res.Code != want || !strings.HasPrefix(res.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("want HTTP %d, got %d: %s", want, res.Code, res.Body.String())
	}
	var value T
	if err := json.Unmarshal(res.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func checkError(t *testing.T, res *httptest.ResponseRecorder, want int) {
	t.Helper()
	body := decode[map[string]string](t, res, want)
	if len(body) != 1 || body["error"] == "" {
		t.Errorf("unexpected error body: %v", body)
	}
}

func user(t *testing.T, r http.Handler, name string) models.User {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"name": name, "email": name + "@example.com"})
	return decode[models.User](t, call(r, "POST", "/users", body), 201)
}

func payload(id uint, title string, tags []string) []byte {
	b, err := json.Marshal(map[string]any{"userId": id, "title": title, "content": "Текст...", "tags": tags})
	if err != nil {
		panic(err)
	}
	return b
}

func note(t *testing.T, r http.Handler, id uint, title string, tags ...string) models.Note {
	t.Helper()
	res := call(r, "POST", "/notes", payload(id, title, tags))
	n := decode[models.Note](t, res, 201)
	if res.Header().Get("Location") != fmt.Sprintf("/notes/%d", n.ID) {
		t.Fatal("incorrect Location")
	}
	return n
}

func size(t *testing.T, d *gorm.DB, table string, want int64) {
	t.Helper()
	var got int64
	if err := d.Table(table).Count(&got).Error; err != nil || got != want {
		t.Fatalf("%s: got %d, want %d, error %v", table, got, want, err)
	}
}

func TestHealthAndRoutes(t *testing.T) {
	r := httpapi.BuildRouter(nil)
	if body := decode[map[string]string](t, call(r, "GET", "/health", nil), 200); body["status"] != "ok" {
		t.Fatal(body)
	}
	checkError(t, call(r, "GET", "/missing", nil), 404)
	res := call(r, "GET", "/users", nil)
	checkError(t, res, 405)
	if res.Header().Get("Allow") != "POST" {
		t.Fatal(res.Header())
	}
}

func TestCreateAndReadPreloadedNote(t *testing.T) {
	_, r := fixture(t)
	u := user(t, r, "Alice")
	n := note(t, r, u.ID, "Первая заметка", "gorm", "go")
	if n.ID == 0 || n.Title != "Первая заметка" || n.Content != "Текст..." || n.UserID != u.ID || n.User.ID != u.ID || n.User.Name != u.Name || n.User.Email != u.Email || len(n.Tags) != 2 || n.Tags[0].Name != "go" || n.Tags[1].Name != "gorm" || n.CreatedAt.IsZero() {
		t.Fatalf("incomplete preloaded note: %+v", n)
	}
	got := decode[models.Note](t, call(r, "GET", fmt.Sprintf("/notes/%d", n.ID), nil), 200)
	if !reflect.DeepEqual(n, got) {
		t.Fatalf("POST differs from GET: %+v / %+v", n, got)
	}
}

func TestRelationshipsInBothDirections(t *testing.T) {
	d, r := fixture(t)
	alice := user(t, r, "alice")
	bob := user(t, r, "bob")
	a := note(t, r, alice.ID, "Первая", "go", "gorm", " go ", "")
	b := note(t, r, alice.ID, "Вторая", "go")
	c := note(t, r, bob.ID, "Третья", "gorm")
	var owner models.User
	if err := d.Preload("Notes", func(q *gorm.DB) *gorm.DB { return q.Order("id") }).First(&owner, alice.ID).Error; err != nil {
		t.Fatal(err)
	}
	if len(owner.Notes) != 2 || owner.Notes[0].ID != a.ID || owner.Notes[1].ID != b.ID {
		t.Fatal(owner.Notes)
	}
	var tag models.Tag
	if err := d.Preload("Notes", func(q *gorm.DB) *gorm.DB { return q.Order("id") }).Where("name = ?", "gorm").First(&tag).Error; err != nil {
		t.Fatal(err)
	}
	if len(tag.Notes) != 2 || tag.Notes[0].ID != a.ID || tag.Notes[1].ID != c.ID {
		t.Fatal(tag.Notes)
	}
	size(t, d, "tags", 2)
	size(t, d, "note_tags", 4)
}

func TestDuplicateEmail(t *testing.T) {
	d, r := fixture(t)
	u := user(t, r, "Alice")
	body, _ := json.Marshal(map[string]string{"name": "Other", "email": u.Email})
	checkError(t, call(r, "POST", "/users", body), 409)
	err := d.Create(&models.User{Name: "Other", Email: u.Email}).Error
	if !errors.Is(err, gorm.ErrDuplicatedKey) {
		t.Fatalf("wrong translated error: %v", err)
	}
	size(t, d, "users", 1)
}

func TestUnknownAuthorRollsBackTags(t *testing.T) {
	d, r := fixture(t)
	u := user(t, r, "Alice")
	note(t, r, u.ID, "Уже сохранена", "go")
	checkError(t, call(r, "POST", "/notes", payload(u.ID+10000, "Чужая заметка", []string{"go", "new"})), 400)
	size(t, d, "notes", 1)
	size(t, d, "tags", 1)
	size(t, d, "note_tags", 1)
}

func TestValidationAndMissingNote(t *testing.T) {
	d, r := fixture(t)
	u := user(t, r, "Alice")
	for _, body := range []string{"{", "null", "{}", `{"name":" ","email":"a@example.com"}`, `{"name":"A","email":"bad"}`, `{"name":"A","email":"a@example.com","extra":7}`, `{} {}`} {
		checkError(t, call(r, "POST", "/users", []byte(body)), 400)
	}
	for _, body := range [][]byte{payload(0, "Заголовок", nil), payload(u.ID, " ", nil), payload(u.ID, strings.Repeat("я", 201), nil), payload(u.ID, "Длинный тег", []string{strings.Repeat("я", 51)})} {
		checkError(t, call(r, "POST", "/notes", body), 400)
	}
	for _, id := range []string{"abc", "0", "-1", "9223372036854775808"} {
		checkError(t, call(r, "GET", "/notes/"+id, nil), 400)
	}
	checkError(t, call(r, "GET", "/notes/9999", nil), 404)
	size(t, d, "users", 1)
	size(t, d, "notes", 0)
	size(t, d, "tags", 0)
}

func TestOptionalTagsAndUnicode(t *testing.T) {
	d, r := fixture(t)
	u := user(t, r, "Alice")
	n := note(t, r, u.ID, strings.Repeat("я", 200))
	if n.Tags == nil || len(n.Tags) != 0 || len([]rune(n.Title)) != 200 {
		t.Fatalf("unexpected empty tags or title: %+v", n)
	}
	long := strings.Repeat("я", 50)
	n = note(t, r, u.ID, "Тег на границе", " "+long+" ", long, "  ")
	if len(n.Tags) != 1 || n.Tags[0].Name != long {
		t.Fatal(n.Tags)
	}
	size(t, d, "note_tags", 1)
}

func TestRepeatMigration(t *testing.T) {
	d, r := fixture(t)
	u := user(t, r, "alice")
	n := note(t, r, u.ID, "До миграции", "go")
	for _, table := range []string{"users", "notes", "tags", "note_tags"} {
		if !d.Migrator().HasTable(table) {
			t.Fatalf("missing table %s", table)
		}
	}
	if err := db.Migrate(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	got := decode[models.Note](t, call(r, "GET", fmt.Sprintf("/notes/%d", n.ID), nil), 200)
	if !reflect.DeepEqual(got, n) {
		t.Fatal("repeat migration changed data")
	}
	size(t, d, "note_tags", 1)
}

func TestParallelNotesReuseTags(t *testing.T) {
	d, r := fixture(t)
	u := user(t, r, "alice")
	const workers = 8
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			tags := []string{"go", "gorm"}
			if i%2 == 1 {
				slices.Reverse(tags)
			}
			<-start
			results <- call(r, "POST", "/notes", payload(u.ID, fmt.Sprintf("Заметка %d", i), tags))
		}(i)
	}
	close(start)
	wg.Wait()
	close(results)
	ids := map[uint]bool{}
	for res := range results {
		n := decode[models.Note](t, res, 201)
		if ids[n.ID] || len(n.Tags) != 2 {
			t.Fatal(n)
		}
		ids[n.ID] = true
	}
	size(t, d, "notes", workers)
	size(t, d, "tags", 2)
	size(t, d, "note_tags", workers*2)
}
