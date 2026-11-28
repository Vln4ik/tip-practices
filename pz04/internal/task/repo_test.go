package task

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func openTestRepo(t *testing.T, path string) *Repo {
	t.Helper()
	r, err := OpenRepo(path)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestReloadAfterEveryMutation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "tasks.json")
	r := openTestRepo(t, path)
	created, err := r.Create("  Выучить chi  ")
	if err != nil || created.ID != 1 || created.Title != "Выучить chi" || created.Done ||
		created.CreatedAt.IsZero() || !created.CreatedAt.Equal(created.UpdatedAt) {
		t.Fatalf("create: %+v, %v", created, err)
	}
	r = openTestRepo(t, path)
	if got, err := r.Get(1); err != nil || got != created {
		t.Fatalf("reloaded create: %+v, %v", got, err)
	}
	changed, err := r.Update(1, "Изучить роутер", true)
	if err != nil || !changed.Done || changed.CreatedAt != created.CreatedAt || changed.UpdatedAt.Before(created.UpdatedAt) {
		t.Fatalf("update: %+v, %v", changed, err)
	}
	r = openTestRepo(t, path)
	if got, err := r.Get(1); err != nil || got != changed {
		t.Fatalf("reloaded update: %+v, %v", got, err)
	}
	if same, err := r.Update(1, changed.Title, true); err != nil || same != changed {
		t.Fatalf("identical PUT changed representation: %+v, %v", same, err)
	}
	if err := r.Delete(1); err != nil {
		t.Fatal(err)
	}
	r = openTestRepo(t, path)
	if _, err := r.Get(1); !errors.Is(err, ErrNotFound) {
		t.Fatal("deleted task reappeared")
	}
	if next, err := r.Create("Следующая"); err != nil || next.ID != 2 {
		t.Fatalf("counter after deletion and reload: %+v, %v", next, err)
	}
}

func TestFailedWritesDoNotChangeState(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "data")
	path := filepath.Join(dir, "tasks.json")
	r := openTestRepo(t, path)
	first, err := r.Create("Первая")
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// The saved snapshot stays in the test's temp directory. A regular file in
	// place of its parent reliably makes persistence fail on all test accounts.
	backup := filepath.Join(base, "saved")
	if err := os.Rename(dir, backup); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Create("Вторая"); err == nil {
		t.Fatal("creation reported success after a write failure")
	}
	if _, err := r.Update(1, "Изменена", true); err == nil {
		t.Fatal("update reported success after a write failure")
	}
	if err := r.Delete(1); err == nil {
		t.Fatal("deletion reported success after a write failure")
	}
	if items := r.List(nil); len(items) != 1 || items[0] != first {
		t.Fatalf("failed mutation changed memory: %+v", items)
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(backup, dir); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("saved snapshot changed")
	}
	if next, err := r.Create("Вторая"); err != nil || next.ID != 2 {
		t.Fatalf("counter advanced on a failed write: %+v, %v", next, err)
	}
}

func TestInvalidSnapshotsArePreserved(t *testing.T) {
	for _, data := range []string{"{", "{}", `{"tasks":[]}`, `{"last_id":-1,"tasks":[]}`,
		`{"last_id":1,"tasks":[{"id":2,"title":"bad"}]}`} {
		path := filepath.Join(t.TempDir(), "tasks.json")
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenRepo(path); err == nil {
			t.Errorf("accepted invalid snapshot %s", data)
		}
		after, err := os.ReadFile(path)
		if err != nil || string(after) != data {
			t.Fatal("bad snapshot was overwritten")
		}
	}
}

func TestConcurrentReadersAndWriters(t *testing.T) {
	const count = 12
	path := filepath.Join(t.TempDir(), "tasks.json")
	r := openTestRepo(t, path)
	start := make(chan struct{})
	var group sync.WaitGroup
	for i := 0; i < count; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			a, err := r.Create("Новая")
			if err != nil {
				t.Error(err)
				return
			}
			if _, err := r.Update(a.ID, "Готова", true); err != nil {
				t.Error(err)
			}
			_ = r.List(nil)
		}()
	}
	close(start)
	group.Wait()
	tasks := openTestRepo(t, path).List(nil)
	if len(tasks) != count {
		t.Fatalf("expected %d tasks, got %d", count, len(tasks))
	}
	for i, item := range tasks {
		if item.ID != int64(i+1) || !item.Done || item.Title != "Готова" {
			t.Fatalf("unexpected item %+v", item)
		}
	}
	copyOfList := r.List(nil)
	copyOfList[0].Title = "Локальное изменение"
	if first, err := r.Get(1); err != nil || first.Title != "Готова" {
		t.Fatal("a reader changed the repo by modifying its result")
	}
}
