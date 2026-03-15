package session

import (
	"context"
	"fmt"
	"time"

	"redditclone/internal/logger"

	"github.com/gomodule/redigo/redis"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type User struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
}

type Repo interface {
	Register(ctx context.Context, username, password string) (*User, error)
	Authorize(ctx context.Context, id, username string) (*User, error)
}

type MemoryRepo struct {
	pool   *redis.Pool
	logger logger.Logger
}

func NewMemoryRepo(pool *redis.Pool, l logger.Logger) *MemoryRepo {
	return &MemoryRepo{
		pool:   pool,
		logger: l.With("component", "redis"),
	}
}

func (r *MemoryRepo) Register(ctx context.Context, username, password string) (*User, error) {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	u := &User{
		ID:           uuid.NewString(),
		Username:     username,
		PasswordHash: string(hashedPassword),
	}

	if err := r.saveSession(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

func (r *MemoryRepo) Authorize(ctx context.Context, id, username string) (*User, error) {
	u := &User{ID: id, Username: username}
	if err := r.saveSession(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

func (r *MemoryRepo) saveSession(ctx context.Context, u *User) error {
	conn, err := r.pool.GetContext(ctx)
	if err != nil {
		return fmt.Errorf("get redis conn: %w", err)
	}
	defer conn.Close()

	key := "sessions:" + u.Username
	ttl := int(24 * time.Hour / time.Second)

	result, err := redis.String(conn.Do("SET", key, u.ID, "EX", ttl))
	if err != nil {
		return fmt.Errorf("redis SET: %w", err)
	}
	if result != "OK" {
		return fmt.Errorf("redis SET: unexpected result %q", result)
	}
	return nil
}
