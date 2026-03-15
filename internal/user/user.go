package user

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"redditclone/internal/logger"
	"redditclone/internal/session"

	_ "github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
)

type StoredUser struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	IsActive     bool      `json:"is_active"`
	Role         string    `json:"role"`
}

type UserStorageManager struct {
	db     *sql.DB
	logger logger.Logger
}

func NewUserStorageManager(l logger.Logger) *UserStorageManager {
	return &UserStorageManager{
		logger: l.With("component", "user-db"),
	}
}

func (mngr *UserStorageManager) InitDB(host string, port int, user, password, dbname string) error {
	dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
		host, port, user, password, dbname)

	var err error
	mngr.db, err = sql.Open("postgres", dsn)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}

	mngr.db.SetMaxOpenConns(10)
	mngr.db.SetMaxIdleConns(10)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err = mngr.db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping db: %w", err)
	}

	mngr.logger.Info("Connected to postgres (users)")
	return nil
}

func (mngr *UserStorageManager) CreateUser(ctx context.Context, u *session.User) error {
	exists, err := mngr.usernameExists(ctx, u.Username)
	if err != nil {
		return fmt.Errorf("check username: %w", err)
	}
	if exists {
		return errors.New("username already taken")
	}

	_, err = mngr.db.ExecContext(ctx, `
		INSERT INTO users (id, username, password_hash, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5)
	`, u.ID, u.Username, u.PasswordHash, time.Now(), time.Now())
	if err != nil {
		return fmt.Errorf("insert user: %w", err)
	}
	return nil
}

func (mngr *UserStorageManager) AuthenticateUser(ctx context.Context, username, password string) (id string, err error) {
	row := mngr.db.QueryRowContext(ctx,
		"SELECT id, password_hash FROM users WHERE username = $1", username)

	var storedHash string
	if err = row.Scan(&id, &storedHash); errors.Is(err, sql.ErrNoRows) {
		return "", errors.New("user not found")
	}
	if err != nil {
		return "", fmt.Errorf("query user: %w", err)
	}

	if err = bcrypt.CompareHashAndPassword([]byte(storedHash), []byte(password)); err != nil {
		return "", errors.New("invalid password")
	}
	return id, nil
}

func (mngr *UserStorageManager) usernameExists(ctx context.Context, username string) (bool, error) {
	var count int
	err := mngr.db.QueryRowContext(ctx,
		"SELECT COUNT(1) FROM users WHERE username = $1", username).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}
