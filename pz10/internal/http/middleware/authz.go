package middleware

import (
	"net/http"
	"slices"

	"github.com/Vln4ik/tip-practices/pz10/internal/http/response"
	"github.com/go-chi/chi/v5"
)

func AuthZ(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := CurrentUser(r)
			if !ok {
				response.Error(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			if !slices.Contains(roles, user.Role) {
				response.Error(w, http.StatusForbidden, "forbidden")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func OwnerOrAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := CurrentUser(r)
		if !ok {
			response.Error(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		if user.Role != "admin" && user.ID != chi.URLParam(r, "id") {
			response.Error(w, http.StatusForbidden, "forbidden")
			return
		}
		next.ServeHTTP(w, r)
	})
}
