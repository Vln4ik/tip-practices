package core_test

import (
	"errors"
	"testing"

	"github.com/Vln4ik/tip-practices/pz10/internal/core"
	"github.com/Vln4ik/tip-practices/pz10/internal/repo"
)

type countedIssuer struct{ subjects []string }

func (i *countedIssuer) Issue(u core.User) (core.TokenPair, error) {
	i.subjects = append(i.subjects, u.ID)
	return core.TokenPair{Access: "test-access"}, nil
}

func TestLoginCredentials(t *testing.T) {
	const password = "local-test-password"
	users, err := repo.NewMemory(password)
	if err != nil {
		t.Fatal(err)
	}
	issuer := &countedIssuer{}
	service, err := core.NewService(users, issuer)
	if err != nil {
		t.Fatal(err)
	}
	pair, err := service.Login("  USER@example.COM ", password)
	if err != nil || pair.Access != "test-access" {
		t.Fatalf("login: pair=%+v err=%v", pair, err)
	}
	for _, attempt := range []struct{ email, password string }{
		{"user@example.com", "incorrect"}, {"missing@example.test", password},
	} {
		if _, err := service.Login(attempt.email, attempt.password); !errors.Is(err, core.ErrInvalidCredentials) {
			t.Fatalf("login for %s: %v", attempt.email, err)
		}
	}
	if len(issuer.subjects) != 1 || issuer.subjects[0] != "2" {
		t.Fatalf("signed for subjects %v", issuer.subjects)
	}
}
