package repo

import (
	"context"
	"github.com/Vln4ik/tip-practices-09-16/pz11/internal/core"
	"testing"
	"time"
)

func TestReturnedNotesAreSnapshots(t *testing.T) {
	r := NewMemory()
	ctx := context.Background()
	n, e := r.Create(ctx, core.NoteCreate{Title: "First"})
	if e != nil {
		t.Fatal(e)
	}
	v := "Two"
	changed, e := r.Patch(ctx, n.ID, core.NoteUpdate{Content: &v})
	if e != nil {
		t.Fatal(e)
	}
	*changed.UpdatedAt = time.Time{}
	rows, _, e := r.List(ctx, core.Query{Page: 1, Limit: 20})
	if e != nil || len(rows) != 1 || rows[0].UpdatedAt.IsZero() {
		t.Fatal(rows, e)
	}
	*rows[0].UpdatedAt = time.Time{}
	got, e := r.Get(ctx, n.ID)
	if e != nil || got.UpdatedAt.IsZero() {
		t.Fatal(got, e)
	}
}
