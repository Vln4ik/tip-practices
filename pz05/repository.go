package main

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type Task struct {
	ID        int
	Title     string
	Done      bool
	CreatedAt time.Time
}

type Repo struct{ db *sql.DB }

func NewRepo(db *sql.DB) *Repo { return &Repo{db: db} }

func (r *Repo) CreateTask(ctx context.Context, title string) (int, error) {
	const q = "INSERT INTO tasks (title) VALUES ($1) RETURNING id"
	var id int
	err := r.db.QueryRowContext(ctx, q, title).Scan(&id)
	return id, err
}

func (r *Repo) ListTasks(ctx context.Context) ([]Task, error) {
	const q = "SELECT id, title, done, created_at FROM tasks ORDER BY id"
	return r.list(ctx, q)
}

func (r *Repo) ListDone(ctx context.Context, done bool) ([]Task, error) {
	const q = "SELECT id, title, done, created_at FROM tasks WHERE done = $1 ORDER BY id"
	return r.list(ctx, q, done)
}

func (r *Repo) list(ctx context.Context, query string, args ...any) ([]Task, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tasks := make([]Task, 0)
	for rows.Next() {
		var t Task
		if err := rows.Scan(&t.ID, &t.Title, &t.Done, &t.CreatedAt); err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return tasks, nil
}

func (r *Repo) FindByID(ctx context.Context, id int) (*Task, error) {
	const q = "SELECT id, title, done, created_at FROM tasks WHERE id = $1"
	var t Task
	if err := r.db.QueryRowContext(ctx, q, id).Scan(&t.ID, &t.Title, &t.Done, &t.CreatedAt); err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *Repo) CreateMany(ctx context.Context, titles []string) error {
	if len(titles) == 0 {
		return ctx.Err()
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // Also runs on early return; after Commit it has no effect.

	const q = "INSERT INTO tasks (title) VALUES ($1)"
	for i, title := range titles {
		if _, err := tx.ExecContext(ctx, q, title); err != nil {
			return fmt.Errorf("insert item %d: %w", i+1, err)
		}
	}
	return tx.Commit()
}
