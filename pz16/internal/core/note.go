package core

import (
	"context"
	"errors"
	"time"
)

var ErrMissing = errors.New("not_found")
var ErrInvalid = errors.New("invalid_input")

type Note struct {
	ID        int64      `json:"id" example:"1"`
	Title     string     `json:"title" example:"Первая заметка"`
	Content   string     `json:"content" example:"Это тест"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
}
type NoteCreate struct {
	Title   string `json:"title" binding:"required" example:"Первая заметка"`
	Content string `json:"content" example:"Это тест"`
}
type NoteUpdate struct {
	Title   *string `json:"title,omitempty" example:"Новый заголовок"`
	Content *string `json:"content,omitempty" example:"Обновлённый текст"`
}
type Query struct {
	Page, Limit int
	Text        string
}
type Repository interface {
	Create(context.Context, NoteCreate) (Note, error)
	Get(context.Context, int64) (Note, error)
	List(context.Context, Query) ([]Note, int, error)
	Patch(context.Context, int64, NoteUpdate) (Note, error)
	Delete(context.Context, int64) error
}
