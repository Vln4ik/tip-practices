package repo

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"github.com/Vln4ik/tip-practices-09-16/pz09/internal/core"
	"github.com/lib/pq"
)

//go:embed schema.sql
var schema string
var ErrTaken = errors.New("email_taken")

type Users struct{ DB *sql.DB }

func (u Users) Migrate(c context.Context) error { _, e := u.DB.ExecContext(c, schema); return e }
func (u Users) Create(c context.Context, email string, hash []byte) (core.User, error) {
	v := core.User{Email: email}
	e := u.DB.QueryRowContext(c, "INSERT INTO users(email,password_hash) VALUES($1,$2) RETURNING id", email, string(hash)).Scan(&v.ID)
	var p *pq.Error
	if errors.As(e, &p) && p.Code == "23505" {
		return v, ErrTaken
	}
	return v, e
}
func (u Users) ByEmail(c context.Context, email string) (core.User, error) {
	var v core.User
	e := u.DB.QueryRowContext(c, "SELECT id,email,password_hash FROM users WHERE email=$1", email).Scan(&v.ID, &v.Email, &v.PasswordHash)
	return v, e
}
