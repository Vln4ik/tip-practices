package service

import (
	"errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"testing"
)

type stub struct {
	users   map[string]User
	failure error
	calls   []string
}

func (s *stub) ByEmail(email string) (User, error) {
	s.calls = append(s.calls, email)
	if s.failure != nil {
		return User{}, s.failure
	}
	u, ok := s.users[email]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}
func TestService_FindIDByEmail(t *testing.T) {
	down := errors.New("store offline")
	for _, c := range []struct {
		name, email      string
		failure, wantErr error
		id               int64
	}{{"found", "a@example.test", nil, nil, 7}, {"missing", "b@example.test", nil, ErrNotFound, 0}, {"repository error", "a@example.test", down, down, 0}} {
		t.Run(c.name, func(t *testing.T) {
			r := &stub{users: map[string]User{"a@example.test": {ID: 7, Email: "a@example.test"}}, failure: c.failure}
			id, e := New(r).FindIDByEmail(c.email)
			if c.wantErr == nil {
				require.NoError(t, e)
			} else {
				require.ErrorIs(t, e, c.wantErr)
			}
			assert.Equal(t, c.id, id)
			assert.Equal(t, []string{c.email}, r.calls)
		})
	}
}
