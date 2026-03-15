package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"redditclone/internal/config"
	"redditclone/internal/handler"
	"redditclone/internal/logger"
	"redditclone/internal/middleware"
	"redditclone/internal/post"
	"redditclone/internal/session"
	"redditclone/internal/user"

	"github.com/gomodule/redigo/redis"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load("./env/.env")
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	loggers, closeLoggers, err := initLoggers()
	if err != nil {
		return fmt.Errorf("init loggers: %w", err)
	}
	defer closeLoggers()

	application, err := newApp(cfg, loggers)
	if err != nil {
		return fmt.Errorf("bootstrap app: %w", err)
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGTERM, syscall.SIGINT)

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- application.run()
	}()

	select {
	case err := <-serverErr:
		return err
	case sig := <-quit:
		slog.Info("signal received", "signal", sig)

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		if err := application.shutdown(ctx); err != nil {
			return fmt.Errorf("graceful shutdown: %w", err)
		}
		slog.Info("server stopped")
		return nil
	}
}

// -----------------------------------------------------------------------------
// Logging
// -----------------------------------------------------------------------------

type appLoggers struct {
	sql   *logger.SlogAdapter
	redis *logger.SlogAdapter
	http  *logger.SlogAdapter
}

func initLoggers() (*appLoggers, func(), error) {
	if err := os.MkdirAll("logs", 0755); err != nil {
		return nil, nil, fmt.Errorf("create logs dir: %w", err)
	}

	sqlFile, err := openLogFile("logs/sql.json")
	if err != nil {
		return nil, nil, err
	}
	redisFile, err := openLogFile("logs/redis.json")
	if err != nil {
		_ = sqlFile.Close()
		return nil, nil, err
	}
	httpFile, err := openLogFile("logs/http.json")
	if err != nil {
		_ = sqlFile.Close()
		_ = redisFile.Close()
		return nil, nil, err
	}

	newAdapter := func(f *os.File, source string) *logger.SlogAdapter {
		h := slog.NewJSONHandler(f, &slog.HandlerOptions{Level: slog.LevelInfo})
		return logger.NewSlogAdapter(slog.New(h).With("source", source))
	}

	loggers := &appLoggers{
		sql:   newAdapter(sqlFile, "sql"),
		redis: newAdapter(redisFile, "redis"),
		http:  newAdapter(httpFile, "http"),
	}
	cleanup := func() {
		_ = sqlFile.Close()
		_ = redisFile.Close()
		_ = httpFile.Close()
	}
	return loggers, cleanup, nil
}

// -----------------------------------------------------------------------------
// App
// -----------------------------------------------------------------------------

type app struct {
	cfg    *config.Config
	server *http.Server
}

func newApp(cfg *config.Config, log *appLoggers) (*app, error) {
	// Redis pool — #5
	redisPool := &redis.Pool{
		MaxIdle:   10,
		MaxActive: 20,
		Dial: func() (redis.Conn, error) {
			return redis.DialURL(cfg.SessionStorage.URL())
		},
	}

	sessionRepo := session.NewMemoryRepo(redisPool, log.redis)

	userManager := user.NewUserStorageManager(log.sql)
	if err := userManager.InitDB(
		cfg.UserStorage.Address, cfg.UserStorage.Port,
		cfg.UserStorage.Username, cfg.UserStorage.Password, cfg.UserStorage.DBName,
	); err != nil {
		return nil, fmt.Errorf("init user db: %w", err)
	}

	postManager := post.NewPostStorageManager(log.sql)
	if err := postManager.InitDB(
		cfg.PostStorage.Address, cfg.PostStorage.Port,
		cfg.PostStorage.Username, cfg.PostStorage.Password, cfg.PostStorage.DBName,
	); err != nil {
		return nil, fmt.Errorf("init post db: %w", err)
	}

	jwtSecret := []byte(cfg.JWTSecret)
	userHandler := handler.NewUserHandler(sessionRepo, userManager, jwtSecret)
	postHandler := handler.NewPostHandler(postManager)

	srv := &http.Server{
		Addr:         cfg.HTTPServer.Address,
		Handler:      buildRouter(userHandler, postHandler, log.http, jwtSecret),
		ReadTimeout:  cfg.HTTPServer.ReadTimeout,
		WriteTimeout: cfg.HTTPServer.WriteTimeout,
		IdleTimeout:  cfg.HTTPServer.IdleTimeout,
	}

	return &app{cfg: cfg, server: srv}, nil
}

func (a *app) run() error {
	slog.Info("server starting", "addr", a.cfg.HTTPServer.Address)
	if err := a.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("listen and serve: %w", err)
	}
	return nil
}

func (a *app) shutdown(ctx context.Context) error {
	slog.Info("graceful shutdown...")
	return a.server.Shutdown(ctx)
}

// -----------------------------------------------------------------------------
// Router
// -----------------------------------------------------------------------------

func buildRouter(
	userHandler *handler.UserHandler,
	postHandler *handler.PostHandler,
	httpLogger *logger.SlogAdapter,
	jwtSecret []byte,
) http.Handler {
	mux := http.NewServeMux()

	// Публичные маршруты
	mux.HandleFunc("POST /api/register", userHandler.Register)
	mux.HandleFunc("POST /api/login", userHandler.Login)
	mux.HandleFunc("GET /api/user/{USER_LOGIN}", postHandler.ListByUser)
	mux.HandleFunc("GET /api/posts", postHandler.List)
	mux.HandleFunc("GET /api/posts/{CATEGORY_NAME}", postHandler.ListByCategory)
	mux.HandleFunc("GET /api/post/{POST_ID}", postHandler.GetByID)

	// Авторизованные маршруты
	authMux := http.NewServeMux()
	authMux.HandleFunc("POST /api/posts", postHandler.Add)
	authMux.HandleFunc("POST /api/post/{POST_ID}", postHandler.AddComment)
	authMux.HandleFunc("DELETE /api/post/{POST_ID}/{COMMENT_ID}", postHandler.DeleteComment)
	authMux.HandleFunc("GET /api/post/{POST_ID}/upvote", postHandler.Upvote)
	authMux.HandleFunc("GET /api/post/{POST_ID}/downvote", postHandler.Downvote)
	authMux.HandleFunc("GET /api/post/{POST_ID}/unvote", postHandler.Unvote)
	authMux.HandleFunc("DELETE /api/post/{POST_ID}", postHandler.Delete)

	mux.Handle("/api/", middleware.NewAuthMiddleware(jwtSecret)(authMux))

	mux.Handle("/", http.FileServer(http.Dir("./static/html")))
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("./static"))))

	return middleware.LoggerMiddleware(httpLogger)(stripTrailingSlash(mux))
}

// -----------------------------------------------------------------------------
// Helpers
// -----------------------------------------------------------------------------

func stripTrailingSlash(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && strings.HasSuffix(r.URL.Path, "/") {
			r.URL.Path = strings.TrimSuffix(r.URL.Path, "/")
		}
		next.ServeHTTP(w, r)
	})
}

func openLogFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		return nil, fmt.Errorf("open log file %s: %w", path, err)
	}
	return f, nil
}
