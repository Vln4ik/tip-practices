package task

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

type Task struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Done      bool      `json:"done"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

var (
	ErrNotFound = errors.New("task not found")
	ErrTitle    = errors.New("title must contain 3 to 100 characters")
)

func cleanTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if n := utf8.RuneCountInString(title); n < 3 || n > 100 {
		return "", ErrTitle
	}
	return title, nil
}
