package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"redditclone/internal/session"
	"redditclone/internal/user"

	"github.com/golang-jwt/jwt/v5"
)

type UserHandler struct {
	repo      session.Repo
	manager   user.UserStorage
	jwtSecret []byte
}

func NewUserHandler(repo session.Repo, manager user.UserStorage, jwtSecret []byte) *UserHandler {
	return &UserHandler{repo: repo, manager: manager, jwtSecret: jwtSecret}
}

type jwtResponse struct {
	Token string `json:"token"`
}

func (h *UserHandler) Register(w http.ResponseWriter, r *http.Request) {
	log := LoggerFromContext(r.Context())
	log.Info("Registering user")

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"message":"invalid request"}`, http.StatusBadRequest)
		return
	}

	ctx := r.Context()

	u, err := h.repo.Register(ctx, req.Username, req.Password)
	if err != nil {
		log.Error("Register session failed", "username", req.Username, "err", err)
		http.Error(w, `{"message":"could not create session"}`, http.StatusInternalServerError)
		return
	}

	if err = h.manager.CreateUser(ctx, u); err != nil {
		log.Error("CreateUser failed", "username", req.Username, "err", err)
		http.Error(w, `{"message":"user already exists"}`, http.StatusConflict)
		return
	}

	token, err := h.generateJWT(u)
	if err != nil {
		log.Error("Failed to generate token", "err", err)
		http.Error(w, `{"message":"could not create token"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(jwtResponse{Token: token})
}

func (h *UserHandler) Login(w http.ResponseWriter, r *http.Request) {
	log := LoggerFromContext(r.Context())
	log.Info("Login attempt")

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"message":"invalid request"}`, http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	id, err := h.manager.AuthenticateUser(ctx, req.Username, req.Password)
	if err != nil {
		log.Error("Auth failed", "username", req.Username, "err", err)
		http.Error(w, `{"message":"invalid credentials"}`, http.StatusUnauthorized)
		return
	}

	u, err := h.repo.Authorize(ctx, id, req.Username)
	if err != nil {
		log.Error("Authorize session failed", "username", req.Username, "err", err)
		http.Error(w, `{"message":"could not create session"}`, http.StatusInternalServerError)
		return
	}

	token, err := h.generateJWT(u)
	if err != nil {
		log.Error("Failed to generate token", "err", err)
		http.Error(w, `{"message":"could not create token"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(jwtResponse{Token: token})
}

func (h *UserHandler) generateJWT(u *session.User) (string, error) {
	claims := jwt.MapClaims{
		"user": map[string]string{
			"id":       u.ID,
			"username": u.Username,
		},
		"exp": time.Now().Add(24 * time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(h.jwtSecret)
}
