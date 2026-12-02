package repo

import (
	"github.com/Vln4ik/tip-practices/pz10/internal/core"
	"golang.org/x/crypto/bcrypt"
)

type Memory struct {
	byID      map[string]core.User
	emailToID map[string]string
}

func NewMemory(password string) (*Memory, error) {
	store := &Memory{byID: make(map[string]core.User), emailToID: make(map[string]string)}
	profiles := []core.User{
		{ID: "1", Email: "admin@example.com", Role: "admin"},
		{ID: "2", Email: "user@example.com", Role: "user"},
	}
	for _, user := range profiles {
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		user.PasswordHash = hash
		store.byID[user.ID] = user
		store.emailToID[user.Email] = user.ID
	}
	return store, nil
}

func (m *Memory) ByID(id string) (core.User, bool) {
	user, ok := m.byID[id]
	return user, ok
}

func (m *Memory) ByEmail(email string) (core.User, bool) {
	return m.ByID(m.emailToID[email])
}

func (m *Memory) Count() int {
	return len(m.byID)
}
