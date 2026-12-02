package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/Vln4ik/tip-practices/pz10/internal/core"
	"github.com/Vln4ik/tip-practices/pz10/internal/http/response"
	"github.com/Vln4ik/tip-practices/pz10/internal/platform/jwt"
)

type identityKey struct{}

func CurrentUser(r *http.Request) (core.User, bool) {
	user, ok := r.Context().Value(identityKey{}).(core.User)
	return user, ok
}

func AuthN(tokens *jwt.Manager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			parts := strings.Fields(r.Header.Get("Authorization"))
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				response.Error(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			claims, err := tokens.Access(parts[1])
			if err != nil {
				response.Error(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			user := core.User{ID: claims.Subject, Email: claims.Email, Role: claims.Role}
			ctx := context.WithValue(r.Context(), identityKey{}, user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
