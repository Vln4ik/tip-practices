package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
)

type Note struct {
	ID      int64     `json:"id"`
	Title   string    `json:"title"`
	Content string    `json:"content,omitempty"`
	Created time.Time `json:"createdAt"`
}
type Store struct {
	Read, Write         *sql.DB
	cache               *redis.Client
	optimized           bool
	prefix              string
	byID, batch, insert *sql.Stmt
	locks               [64]sync.RWMutex
}

func pool(uri string, n int) (*sql.DB, error) {
	d, e := sql.Open("pgx", uri)
	if e != nil {
		return nil, e
	}
	d.SetMaxOpenConns(n)
	d.SetMaxIdleConns(n)
	d.SetConnMaxLifetime(30 * time.Minute)
	d.SetConnMaxIdleTime(5 * time.Minute)
	return d, nil
}
func Open(ctx context.Context, rdsn, wdsn, redisAddr, prefix string, open int, optimized bool) (*Store, error) {
	if open < 1 || open > 100 || rdsn == "" || wdsn == "" {
		return nil, errors.New("set read/write DSNs and POOL_MAX (1..100)")
	}
	r, e := pool(rdsn, open)
	if e != nil {
		return nil, e
	}
	w, e := pool(wdsn, 4)
	if e != nil {
		r.Close()
		return nil, e
	}
	s := &Store{Read: r, Write: w, optimized: optimized, prefix: prefix}
	ok := false
	defer func() {
		if !ok {
			s.Close()
		}
	}()
	if e = r.PingContext(ctx); e != nil {
		return nil, e
	}
	if e = w.PingContext(ctx); e != nil {
		return nil, e
	}
	if optimized {
		if s.byID, e = r.PrepareContext(ctx, "SELECT id,title,content,created_at FROM notes WHERE id=$1"); e != nil {
			return nil, e
		}
		if s.batch, e = r.PrepareContext(ctx, "SELECT id,title,content,created_at FROM notes WHERE id=ANY($1::bigint[])"); e != nil {
			return nil, e
		}
		if s.insert, e = w.PrepareContext(ctx, "INSERT INTO notes(title,content) VALUES($1,$2) RETURNING id"); e != nil {
			return nil, e
		}
		if redisAddr != "" {
			s.cache = redis.NewClient(&redis.Options{Addr: redisAddr, ContextTimeoutEnabled: true, MaxRetries: -1})
			if e = s.cache.Ping(ctx).Err(); e != nil {
				return nil, e
			}
		}
	}
	ok = true
	return s, nil
}
func (s *Store) Close() {
	for _, st := range []*sql.Stmt{s.byID, s.batch, s.insert} {
		if st != nil {
			st.Close()
		}
	}
	if s.cache != nil {
		s.cache.Close()
	}
	s.Read.Close()
	s.Write.Close()
}
func (s *Store) key(id int64) string { return s.prefix + ":" + strconv.FormatInt(id, 10) }

type scanner interface{ Scan(...any) error }

func read(row scanner) (Note, error) {
	var n Note
	e := row.Scan(&n.ID, &n.Title, &n.Content, &n.Created)
	return n, e
}
func (s *Store) Get(ctx context.Context, id int64) (Note, string, error) {
	if s.cache != nil {
		lock := &s.locks[uint64(id)%64]
		lock.RLock()
		defer lock.RUnlock()
		b, e := s.cache.Get(ctx, s.key(id)).Bytes()
		var n Note
		if e == nil && json.Unmarshal(b, &n) == nil && n.ID == id {
			return n, "hit", nil
		}
	}
	var row *sql.Row
	if s.optimized {
		row = s.byID.QueryRowContext(ctx, id)
	} else {
		row = s.Read.QueryRowContext(ctx, "SELECT id,title,content,created_at FROM notes WHERE id=$1", id)
	}
	n, e := read(row)
	if e == nil && s.cache != nil {
		b, err := json.Marshal(n)
		if err == nil {
			_ = s.cache.Set(ctx, s.key(id), b, 45*time.Second).Err()
		}
	}
	return n, "miss", e
}

type Cursor struct {
	Time time.Time
	ID   int64
}

func (s *Store) List(ctx context.Context, limit, offset int, after *Cursor, q string) ([]Note, error) {
	args := []any{}
	query := "SELECT id,title,created_at FROM notes"
	if q != "" {
		args = append(args, q)
		query += " WHERE to_tsvector('simple',title) @@ plainto_tsquery('simple',$1)"
	}
	if after != nil {
		sep := " WHERE "
		if q != "" {
			sep = " AND "
		}
		n := len(args)
		query += sep + fmt.Sprintf("(created_at,id) < ($%d,$%d)", n+1, n+2)
		args = append(args, after.Time, after.ID)
	}
	n := len(args)
	query += fmt.Sprintf(" ORDER BY created_at DESC,id DESC LIMIT $%d OFFSET $%d", n+1, n+2)
	args = append(args, limit, offset)
	rows, e := s.Read.QueryContext(ctx, query, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := make([]Note, 0, limit)
	for rows.Next() {
		var v Note
		if e = rows.Scan(&v.ID, &v.Title, &v.Created); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *Store) Batch(ctx context.Context, ids []int64) ([]Note, error) {
	out := make([]Note, 0, len(ids))
	if !s.optimized {
		for _, id := range ids {
			v, e := read(s.Read.QueryRowContext(ctx, "SELECT id,title,content,created_at FROM notes WHERE id=$1", id))
			if errors.Is(e, sql.ErrNoRows) {
				continue
			}
			if e != nil {
				return nil, e
			}
			out = append(out, v)
		}
		return out, nil
	}
	rows, e := s.batch.QueryContext(ctx, ids)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	by := make(map[int64]Note, len(ids))
	for rows.Next() {
		v, e := read(rows)
		if e != nil {
			return nil, e
		}
		by[v.ID] = v
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	for _, id := range ids {
		if v, ok := by[id]; ok {
			out = append(out, v)
		}
	}
	return out, nil
}
func (s *Store) Create(ctx context.Context, title, content string) (int64, error) {
	tx, e := s.Write.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	var id int64
	if s.insert != nil {
		e = tx.StmtContext(ctx, s.insert).QueryRowContext(ctx, title, content).Scan(&id)
	} else {
		e = tx.QueryRowContext(ctx, "INSERT INTO notes(title,content) VALUES($1,$2) RETURNING id", title, content).Scan(&id)
	}
	if e != nil {
		return 0, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO note_events(note_id,operation) VALUES($1,'create')", id); e != nil {
		return 0, e
	}
	return id, tx.Commit()
}
func (s *Store) Change(ctx context.Context, id int64, title, content *string, remove bool) error {
	l := &s.locks[uint64(id)%64]
	l.Lock()
	defer l.Unlock()
	if s.cache != nil {
		if e := s.cache.Del(ctx, s.key(id)).Err(); e != nil {
			return e
		}
	}
	tx, e := s.Write.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var res sql.Result
	op := "patch"
	if remove {
		op = "delete"
		res, e = tx.ExecContext(ctx, "DELETE FROM notes WHERE id=$1", id)
	} else {
		res, e = tx.ExecContext(ctx, "UPDATE notes SET title=COALESCE($2,title),content=COALESCE($3,content) WHERE id=$1", id, title, content)
	}
	if e != nil {
		return e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return e
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO note_events(note_id,operation) VALUES($1,$2)", id, op); e != nil {
		return e
	}
	return tx.Commit()
}
