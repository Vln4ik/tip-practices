package repo

import (
	"context"
	"database/sql"
	"errors"
	"github.com/Vln4ik/tip-practices-09-16/pz16/internal/core"
)

type Postgres struct{ DB *sql.DB }

const fields = "id,title,content,created_at,updated_at"

type scanner interface{ Scan(...any) error }

func read(row scanner) (core.Note, error) {
	var n core.Note
	e := row.Scan(&n.ID, &n.Title, &n.Content, &n.CreatedAt, &n.UpdatedAt)
	if errors.Is(e, sql.ErrNoRows) {
		return n, core.ErrMissing
	}
	return n, e
}
func (p Postgres) Create(c context.Context, in core.NoteCreate) (core.Note, error) {
	return read(p.DB.QueryRowContext(c, "INSERT INTO notes(title,content) VALUES($1,$2) RETURNING "+fields, in.Title, in.Content))
}
func (p Postgres) Get(c context.Context, id int64) (core.Note, error) {
	return read(p.DB.QueryRowContext(c, "SELECT "+fields+" FROM notes WHERE id=$1", id))
}
func (p Postgres) Patch(c context.Context, id int64, in core.NoteUpdate) (core.Note, error) {
	return read(p.DB.QueryRowContext(c, "UPDATE notes SET title=COALESCE($2,title), content=COALESCE($3,content) WHERE id=$1 RETURNING "+fields, id, in.Title, in.Content))
}
func (p Postgres) Delete(c context.Context, id int64) error {
	r, e := p.DB.ExecContext(c, "DELETE FROM notes WHERE id=$1", id)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e == nil && n == 0 {
		return core.ErrMissing
	}
	return e
}
func (p Postgres) List(c context.Context, q core.Query) ([]core.Note, int, error) {
	tx, e := p.DB.BeginTx(c, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return nil, 0, e
	}
	defer tx.Rollback()
	const filter = " FROM notes WHERE strpos(lower(title),lower($1))>0"
	var count int
	if e = tx.QueryRowContext(c, "SELECT count(*)"+filter, q.Text).Scan(&count); e != nil {
		return nil, 0, e
	}
	rs, e := tx.QueryContext(c, "SELECT "+fields+filter+" ORDER BY id DESC LIMIT $2 OFFSET $3", q.Text, q.Limit, (q.Page-1)*q.Limit)
	if e != nil {
		return nil, 0, e
	}
	defer rs.Close()
	out := make([]core.Note, 0)
	for rs.Next() {
		n, e := read(rs)
		if e != nil {
			return nil, 0, e
		}
		out = append(out, n)
	}
	if e = rs.Err(); e != nil {
		return nil, 0, e
	}
	return out, count, tx.Commit()
}
