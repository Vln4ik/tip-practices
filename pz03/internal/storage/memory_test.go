package storage

import (
	"sync"
	"testing"
)

func TestConcurrentTaskSnapshots(t *testing.T) {
	const count = 32
	s := NewMemoryStore()
	start := make(chan struct{})
	var group sync.WaitGroup
	for i := 0; i < count; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			task := s.Create("parallel")
			if updated, ok := s.SetDone(task.ID, true); !ok || !updated.Done {
				t.Errorf("failed to update %d", task.ID)
			}
			_ = s.List("PAR")
		}()
	}
	close(start)
	group.Wait()
	tasks := s.List("")
	if len(tasks) != count {
		t.Fatalf("got %d tasks, want %d", len(tasks), count)
	}
	for i, task := range tasks {
		if task.ID != int64(i+1) || !task.Done {
			t.Fatalf("unexpected task in snapshot: %+v", task)
		}
	}
	tasks[0].Title = "changed in a snapshot"
	if first, ok := s.Get(1); !ok || first.Title != "parallel" {
		t.Fatal("a caller changed stored data through a snapshot")
	}
}
