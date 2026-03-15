package user

import (
	"context"

	"redditclone/internal/session"
)

type UserStorage interface {
	CreateUser(ctx context.Context, user *session.User) error
	AuthenticateUser(ctx context.Context, username, password string) (id string, err error)
}
