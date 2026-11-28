package service

import "errors"

type User struct {
	ID    int64
	Email string
}

var ErrNotFound = errors.New("user not found")

type UserRepo interface{ ByEmail(string) (User, error) }
