package task

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"time"
)

// LastID survives deletion of the last task and a process restart.
type snapshot struct {
	LastID int64  `json:"last_id"`
	Tasks  []Task `json:"tasks"`
}

type Repo struct {
	mu    sync.RWMutex
	path  string
	state snapshot // ordered by ascending ID
}

func OpenRepo(path string) (*Repo, error) {
	r := &Repo{path: path, state: snapshot{Tasks: []Task{}}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read task file: %w", err)
	}
	s := snapshot{LastID: -1} // distinguish an absent counter from a valid new counter
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("decode task file: %w", err)
	}
	if s.Tasks == nil || s.LastID < 0 {
		return nil, errors.New("invalid task file: expected a tasks array and non-negative last_id")
	}
	sort.Slice(s.Tasks, func(i, j int) bool { return s.Tasks[i].ID < s.Tasks[j].ID })
	var prev int64
	for _, t := range s.Tasks {
		title, err := cleanTitle(t.Title)
		if err != nil || title != t.Title || t.ID <= prev || t.ID > s.LastID ||
			t.CreatedAt.IsZero() || t.UpdatedAt.Before(t.CreatedAt) {
			return nil, fmt.Errorf("invalid task file: inconsistent record with id %d", t.ID)
		}
		prev = t.ID
	}
	r.state = s
	return r, nil
}

func (s snapshot) index(id int64) (int, bool) {
	i := sort.Search(len(s.Tasks), func(i int) bool { return s.Tasks[i].ID >= id })
	return i, i < len(s.Tasks) && s.Tasks[i].ID == id
}

// Each mutation works on its own slice. A failed save leaves the live state intact.
func (s snapshot) copy(extra int) snapshot {
	tasks := make([]Task, len(s.Tasks), len(s.Tasks)+extra)
	copy(tasks, s.Tasks)
	return snapshot{LastID: s.LastID, Tasks: tasks}
}

func (r *Repo) commit(next snapshot) error {
	dir := filepath.Dir(r.path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tasks-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err = enc.Encode(next); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.Rename(f.Name(), r.path); err != nil {
		return err
	}
	r.state = next
	return nil
}

// List returns an independent, ID-ordered snapshot matching the filter.
func (r *Repo) List(done *bool) []Task {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Task, 0, len(r.state.Tasks))
	for _, t := range r.state.Tasks {
		if done == nil || t.Done == *done {
			out = append(out, t)
		}
	}
	return out
}

func (r *Repo) Get(id int64) (Task, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	i, ok := r.state.index(id)
	if !ok {
		return Task{}, ErrNotFound
	}
	return r.state.Tasks[i], nil
}

func (r *Repo) Create(title string) (Task, error) {
	title, err := cleanTitle(title)
	if err != nil {
		return Task{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.state.LastID == math.MaxInt64 {
		return Task{}, errors.New("task IDs exhausted")
	}
	next := r.state.copy(1)
	next.LastID++
	now := time.Now().UTC()
	t := Task{ID: next.LastID, Title: title, CreatedAt: now, UpdatedAt: now}
	next.Tasks = append(next.Tasks, t)
	if err := r.commit(next); err != nil {
		return Task{}, err
	}
	return t, nil
}

func (r *Repo) Update(id int64, title string, done bool) (Task, error) {
	title, err := cleanTitle(title)
	if err != nil {
		return Task{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	i, ok := r.state.index(id)
	if !ok {
		return Task{}, ErrNotFound
	}
	t := r.state.Tasks[i]
	if t.Title == title && t.Done == done {
		return t, nil
	}
	t.Title, t.Done = title, done
	if now := time.Now().UTC(); now.After(t.UpdatedAt) {
		t.UpdatedAt = now
	}
	next := r.state.copy(0)
	next.Tasks[i] = t
	if err := r.commit(next); err != nil {
		return Task{}, err
	}
	return t, nil
}

func (r *Repo) Delete(id int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	i, ok := r.state.index(id)
	if !ok {
		return ErrNotFound
	}
	next := r.state.copy(0)
	next.Tasks = slices.Delete(next.Tasks, i, i+1)
	return r.commit(next)
}
