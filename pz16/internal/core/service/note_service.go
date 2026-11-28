package service

import (
	"context"
	"github.com/Vln4ik/tip-practices-09-16/pz16/internal/core"
	"strings"
)

type Service struct{ Repo core.Repository }

func (s Service) Create(ctx context.Context, in core.NoteCreate) (core.Note, error) {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return core.Note{}, core.ErrInvalid
	}
	return s.Repo.Create(ctx, in)
}
func (s Service) Get(ctx context.Context, id int64) (core.Note, error) { return s.Repo.Get(ctx, id) }
func (s Service) List(ctx context.Context, q core.Query) ([]core.Note, int, error) {
	if q.Page < 1 || q.Page > 1000000 || q.Limit < 1 || q.Limit > 100 {
		return nil, 0, core.ErrInvalid
	}
	q.Text = strings.TrimSpace(q.Text)
	return s.Repo.List(ctx, q)
}
func (s Service) Patch(ctx context.Context, id int64, in core.NoteUpdate) (core.Note, error) {
	if in.Title == nil && in.Content == nil {
		return core.Note{}, core.ErrInvalid
	}
	if in.Title != nil {
		v := strings.TrimSpace(*in.Title)
		if v == "" {
			return core.Note{}, core.ErrInvalid
		}
		in.Title = &v
	}
	return s.Repo.Patch(ctx, id, in)
}
func (s Service) Delete(ctx context.Context, id int64) error { return s.Repo.Delete(ctx, id) }
