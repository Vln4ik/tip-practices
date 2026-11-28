package notes

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/Vln4ik/pz8-mongo/internal/db"
	"github.com/joho/godotenv"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func testRepo(t *testing.T) *Repo {
	t.Helper()
	uri := os.Getenv("MONGO_TEST_URI")
	if uri == "" {
		uri = os.Getenv("MONGO_URI")
	}
	if uri == "" {
		values, _ := godotenv.Read("../../.env")
		uri = values["MONGO_URI"]
	}
	if uri == "" {
		uri = db.LocalURI
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client, err := db.ConnectMongo(ctx, uri)
	if err != nil {
		t.Fatalf("start MongoDB with docker compose up -d --wait: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Disconnect(client); err != nil {
			t.Error(err)
		}
	})
	// A test can drop only the database name it generated itself.
	database := client.Database("pz8_test_" + primitive.NewObjectID().Hex())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := database.Drop(ctx); err != nil {
			t.Error(err)
		}
	})
	r, err := NewRepo(ctx, database)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func bounded(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func mustNote(t *testing.T, r *Repo, ctx context.Context, title, content string) Note {
	t.Helper()
	n, err := r.Create(ctx, title, content, nil)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCreateAndGet(t *testing.T) {
	r := testRepo(t)
	ctx := bounded(t)
	created := mustNote(t, r, ctx, "T1", "C1")
	got, err := r.ByID(ctx, created.ID.Hex())
	if err != nil || got.ID.IsZero() || got.Title != "T1" || !reflect.DeepEqual(got, created) {
		t.Fatalf("round trip: %+v, %v", got, err)
	}
}

func TestDuplicateTitle(t *testing.T) {
	r := testRepo(t)
	ctx := bounded(t)
	a := mustNote(t, r, ctx, "Alpha", "A")
	b := mustNote(t, r, ctx, "Beta", "B")
	if _, err := r.Create(ctx, "Alpha", "duplicate", nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("create: %v", err)
	}
	content := "changed"
	_, err := r.Update(ctx, b.ID.Hex(), Changes{Title: &a.Title, Content: &content})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("patch: %v", err)
	}
	got, err := r.ByID(ctx, b.ID.Hex())
	if err != nil || !reflect.DeepEqual(got, b) {
		t.Fatal("failed PATCH changed the note", got, err)
	}
}

func TestPatchFieldsAndDelete(t *testing.T) {
	r := testRepo(t)
	ctx := bounded(t)
	n := mustNote(t, r, ctx, "One", "Text")
	empty := ""
	future := bsonDate(time.Now().Add(time.Hour))
	got, err := r.Update(ctx, n.ID.Hex(), Changes{Content: &empty, SetExpiry: true, ExpiresAt: &future})
	if err != nil || got.Content != "" || got.Title != n.Title || !got.CreatedAt.Equal(n.CreatedAt) || got.ExpiresAt == nil || !got.ExpiresAt.Equal(future) {
		t.Fatal(got, err)
	}
	title := "Two"
	got, err = r.Update(ctx, n.ID.Hex(), Changes{Title: &title})
	if err != nil || got.Title != "Two" || got.ExpiresAt == nil || !got.ExpiresAt.Equal(future) {
		t.Fatal(got, err)
	}
	got, err = r.Update(ctx, n.ID.Hex(), Changes{SetExpiry: true})
	if err != nil || got.ExpiresAt != nil {
		t.Fatal(got, err)
	}
	var doc bson.Raw
	if err := r.col.FindOne(ctx, bson.M{"_id": n.ID}).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if _, err := doc.LookupErr("expiresAt"); err == nil {
		t.Fatal("expiry field remains in BSON")
	}
	if err := r.Delete(ctx, n.ID.Hex()); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ByID(ctx, n.ID.Hex()); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := r.Delete(ctx, n.ID.Hex()); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestFullTextUsesTitle(t *testing.T) {
	r := testRepo(t)
	ctx := bounded(t)
	one := mustNote(t, r, ctx, "First note", "body")
	mustNote(t, r, ctx, "Second note", "first")
	rows, _, err := r.List(ctx, ListOptions{Query: "FIRST"})
	if err != nil || len(rows) != 1 || rows[0].ID != one.ID {
		t.Fatal(rows, err)
	}
	title := "Третья заметка"
	if _, err := r.Update(ctx, one.ID.Hex(), Changes{Title: &title}); err != nil {
		t.Fatal(err)
	}
	rows, _, err = r.List(ctx, ListOptions{Query: "first"})
	if err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
	rows, _, err = r.List(ctx, ListOptions{Query: "ЗАМЕТКА"})
	if err != nil || len(rows) != 1 || rows[0].ID != one.ID {
		t.Fatal(rows, err)
	}
}

func TestOffsetAndCursorPages(t *testing.T) {
	r := testRepo(t)
	ctx := bounded(t)
	var ns []Note
	for i := 1; i <= 5; i++ {
		ns = append(ns, mustNote(t, r, ctx, fmt.Sprintf("Page %d", i), ""))
	}
	p, _, err := r.List(ctx, ListOptions{Skip: 1, Limit: 2})
	if err != nil || len(p) != 2 || p[0].ID != ns[3].ID || p[1].ID != ns[2].ID {
		t.Fatal(p, err)
	}
	first, next, err := r.List(ctx, ListOptions{Cursor: true, Limit: 2, Query: "Page"})
	if err != nil || len(first) != 2 || first[0].ID != ns[4].ID || next != ns[3].ID.Hex() {
		t.Fatal(first, next, err)
	}
	mustNote(t, r, ctx, "Page newer", "")
	if err := r.Delete(ctx, ns[3].ID.Hex()); err != nil {
		t.Fatal(err)
	}
	boundary := ns[3].ID
	second, next, err := r.List(ctx, ListOptions{Cursor: true, Limit: 2, After: &boundary, Query: "Page"})
	if err != nil || len(second) != 2 || second[0].ID != ns[2].ID || next != ns[1].ID.Hex() {
		t.Fatal(second, next, err)
	}
	boundary = ns[1].ID
	last, next, err := r.List(ctx, ListOptions{Cursor: true, Limit: 2, After: &boundary, Query: "Page"})
	if err != nil || len(last) != 1 || last[0].ID != ns[0].ID || next != "" {
		t.Fatal(last, next, err)
	}
}

func TestUnicodeAggregation(t *testing.T) {
	r := testRepo(t)
	ctx := bounded(t)
	s, err := r.Statistics(ctx)
	if err != nil || s != (Stats{}) {
		t.Fatal(s, err)
	}
	mustNote(t, r, ctx, "A", "Привет")
	b := mustNote(t, r, ctx, "B", "Go🙂")
	s, err = r.Statistics(ctx)
	if err != nil || s.Count != 2 || s.AvgContentLength != 4.5 {
		t.Fatal(s, err)
	}
	if err := r.Delete(ctx, b.ID.Hex()); err != nil {
		t.Fatal(err)
	}
	s, err = r.Statistics(ctx)
	if err != nil || s.Count != 1 || s.AvgContentLength != 6 {
		t.Fatal(s, err)
	}
}

func TestConcurrentCreatesRespectUniqueIndex(t *testing.T) {
	r := testRepo(t)
	ctx := bounded(t)
	const attempts = 8
	start := make(chan struct{})
	results := make(chan error, attempts)
	var wg sync.WaitGroup
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := r.Create(ctx, "Same title", "one winner", nil)
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	var won, conflict int
	for err := range results {
		switch {
		case err == nil:
			won++
		case errors.Is(err, ErrConflict):
			conflict++
		default:
			t.Fatal(err)
		}
	}
	if won != 1 || conflict != attempts-1 {
		t.Fatalf("%d created, %d conflicts", won, conflict)
	}
}

func TestConcurrentPatchesPreserveIndependentFields(t *testing.T) {
	r := testRepo(t)
	ctx := bounded(t)
	n := mustNote(t, r, ctx, "Original", "Original")
	title, body := "New title", "New body"
	start := make(chan struct{})
	done := make(chan error, 2)
	for _, c := range []Changes{{Title: &title}, {Content: &body}} {
		go func(c Changes) { <-start; _, err := r.Update(ctx, n.ID.Hex(), c); done <- err }(c)
	}
	close(start)
	for i := 0; i < 2; i++ {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	got, err := r.ByID(ctx, n.ID.Hex())
	if err != nil || got.Title != title || got.Content != body {
		t.Fatal(got, err)
	}
}

func TestIndexesAndCancelledContext(t *testing.T) {
	r := testRepo(t)
	ctx := bounded(t)
	cur, err := r.col.Indexes().List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var idx []bson.Raw
	if err := cur.All(ctx, &idx); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, s := range idx {
		name := s.Lookup("name").StringValue()
		found[name] = true
		switch name {
		case "title_1":
			if !s.Lookup("unique").Boolean() {
				t.Fatal("title is not unique")
			}
		case "title_text":
			if s.Lookup("weights", "title").AsInt64() != 1 {
				t.Fatal("missing text index on title")
			}
		case "expiresAt_1":
			if s.Lookup("expireAfterSeconds").AsInt64() != 0 {
				t.Fatal("wrong TTL option")
			}
		}
	}
	for _, name := range []string{"_id_", "title_1", "title_text", "expiresAt_1", "createdAt_-1__id_-1"} {
		if !found[name] {
			t.Fatalf("missing %s", name)
		}
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.ByID(cancelled, primitive.NewObjectID().Hex()); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestTTLMonitorDeletesOnlyExpired(t *testing.T) {
	t.Parallel()
	r := testRepo(t)
	ctx, cancel := context.WithTimeout(context.Background(), 140*time.Second)
	defer cancel()
	keep := mustNote(t, r, ctx, "Permanent", "keep")
	at := bsonDate(time.Now().Add(2 * time.Second))
	exp, err := r.Create(ctx, "Temporary", "remove", &at)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := r.ByID(ctx, exp.ID.Hex()); err != nil || n.ExpiresAt == nil || !n.ExpiresAt.Equal(at) {
		t.Fatal(n, err)
	}
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			t.Fatal("TTL monitor did not delete expired note before the test deadline")
		case <-ticker.C:
			_, err = r.ByID(ctx, exp.ID.Hex())
			if errors.Is(err, ErrNotFound) {
				if time.Now().Before(at) {
					t.Fatal("document expired early")
				}
				if _, err := r.ByID(ctx, keep.ID.Hex()); err != nil {
					t.Fatal(err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestPaginationDefaultsAndLimit(t *testing.T) {
	r := testRepo(t)
	ctx := bounded(t)
	for i := 0; i < 24; i++ {
		mustNote(t, r, ctx, fmt.Sprintf("Document %02d", i), "")
	}
	for _, p := range []ListOptions{{}, {Limit: -1, Skip: -1}, {Limit: 201}} {
		page, _, err := r.List(ctx, p)
		if err != nil || len(page) != 20 || page[0].Title != "Document 23" {
			t.Fatal(len(page), err)
		}
	}
	page, _, err := r.List(ctx, ListOptions{Limit: 200, Skip: 20})
	if err != nil || len(page) != 4 || page[3].Title != "Document 00" {
		t.Fatal(page, err)
	}
}
