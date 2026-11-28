package repo

import (
	"context"
	"github.com/Vln4ik/tip-practices-09-16/pz11/internal/core"
	"sort"
	"strings"
	"sync"
	"time"
)

type Memory struct {
	mu    sync.RWMutex
	next  int64
	notes map[int64]core.Note
}

func NewMemory() *Memory { return &Memory{notes: map[int64]core.Note{}} }
func (m *Memory) Create(_ context.Context, in core.NoteCreate) (core.Note, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next++
	n := core.Note{ID: m.next, Title: in.Title, Content: in.Content, CreatedAt: time.Now().UTC()}
	m.notes[n.ID] = n
	return copyNote(n), nil
}
func (m *Memory) Get(_ context.Context, id int64) (core.Note, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n, ok := m.notes[id]
	if !ok {
		return n, core.ErrMissing
	}
	return copyNote(n), nil
}
func (m *Memory) List(_ context.Context, q core.Query) ([]core.Note, int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]core.Note, 0)
	needle := strings.ToLower(q.Text)
	for _, n := range m.notes {
		if strings.Contains(strings.ToLower(n.Title), needle) {
			out = append(out, copyNote(n))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	count := len(out)
	start := min(count, (q.Page-1)*q.Limit)
	return out[start:min(count, start+q.Limit)], count, nil
}
func (m *Memory) Patch(_ context.Context, id int64, in core.NoteUpdate) (core.Note, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.notes[id]
	if !ok {
		return n, core.ErrMissing
	}
	if in.Title != nil {
		n.Title = *in.Title
	}
	if in.Content != nil {
		n.Content = *in.Content
	}
	now := time.Now().UTC()
	n.UpdatedAt = &now
	m.notes[id] = n
	return copyNote(n), nil
}
func (m *Memory) Delete(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.notes[id]; !ok {
		return core.ErrMissing
	}
	delete(m.notes, id)
	return nil
}

func copyNote(n core.Note) core.Note {
	if n.UpdatedAt != nil {
		stamp := *n.UpdatedAt
		n.UpdatedAt = &stamp
	}
	return n
}
