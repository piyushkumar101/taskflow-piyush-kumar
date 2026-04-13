package middleware

import (
	"context"
	"net/http"

	"github.com/google/uuid"
)

type contextKey string

const userKey contextKey = "current_user"

type CurrentUser struct {
	ID    uuid.UUID
	Email string
}

func WithCurrentUser(ctx context.Context, user CurrentUser) context.Context {
	return context.WithValue(ctx, userKey, user)
}

func GetCurrentUser(r *http.Request) (CurrentUser, bool) {
	user, ok := r.Context().Value(userKey).(CurrentUser)
	return user, ok
}
