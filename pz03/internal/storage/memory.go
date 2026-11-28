package storage

import (
	"sort"
	"strings"
	"sync"
)

// Task is returned by value so that a reader cannot mutate the store.
type Task struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

type MemoryStore struct {
	mu     sync.RWMutex
	lastID int64
	tasks  map[int64]Task
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{tasks: make(map[int64]Task)}
}

func (s *MemoryStore) Create(title string) Task {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastID++
	t := Task{ID: s.lastID, Title: title}
	s.tasks[t.ID] = t
	return t
}

func (s *MemoryStore) Get(id int64) (Task, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.tasks[id]
	return t, ok
}

// List returns a snapshot in creation order. An empty query matches all tasks.
func (s *MemoryStore) List(query string) []Task {
	needle := strings.ToLower(strings.TrimSpace(query))
	s.mu.RLock()
	tasks := make([]Task, 0, len(s.tasks))
	for _, t := range s.tasks {
		if needle == "" || strings.Contains(strings.ToLower(t.Title), needle) {
			tasks = append(tasks, t)
		}
	}
	s.mu.RUnlock()
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].ID < tasks[j].ID })
	return tasks
}

func (s *MemoryStore) SetDone(id int64, done bool) (Task, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tasks[id]
	if !ok {
		return Task{}, false
	}
	t.Done = done
	s.tasks[id] = t
	return t, true
}

func (s *MemoryStore) Delete(id int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.tasks[id]; !ok {
		return false
	}
	delete(s.tasks, id)
	return true
}
