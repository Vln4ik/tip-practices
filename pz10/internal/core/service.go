package core

import (
	"errors"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

type Users interface {
	ByEmail(email string) (User, bool)
	ByID(id string) (User, bool)
	Count() int
}

type TokenIssuer interface {
	Issue(User) (TokenPair, error)
}

type Service struct {
	Users        Users
	issuer       TokenIssuer
	fallbackHash []byte
}

func NewService(users Users, issuer TokenIssuer) (*Service, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte("unknown-profile"), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	return &Service{Users: users, issuer: issuer, fallbackHash: hash}, nil
}

func (s *Service) Login(email, password string) (TokenPair, error) {
	user, found := s.Users.ByEmail(strings.ToLower(strings.TrimSpace(email)))
	hash := s.fallbackHash
	if found {
		hash = user.PasswordHash
	}
	match := bcrypt.CompareHashAndPassword(hash, []byte(password))
	if match != nil || !found {
		return TokenPair{}, ErrInvalidCredentials
	}
	return s.issuer.Issue(user)
}
