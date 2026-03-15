package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sort"
	"time"

	"redditclone/internal/logger"
	"redditclone/internal/middleware"
	"redditclone/internal/post"

	"github.com/google/uuid"
)

type PostHandler struct {
	repo post.PostStorage
}

func NewPostHandler(repo post.PostStorage) *PostHandler {
	return &PostHandler{repo: repo}
}

func (h *PostHandler) List(w http.ResponseWriter, r *http.Request) {
	log := LoggerFromContext(r.Context())
	log.Info("List all posts")

	posts, err := h.repo.GetAll(r.Context())
	if err != nil {
		log.Error("Failed to fetch posts", "err", err)
		http.Error(w, `{"error":"db error"}`, http.StatusInternalServerError)
		return
	}
	for _, p := range posts {
		p.CalculateUpvotePercentage()
	}
	writeJSON(w, http.StatusOK, posts)
}

func (h *PostHandler) Add(w http.ResponseWriter, r *http.Request) {
	log := LoggerFromContext(r.Context())
	log.Info("Adding post")

	var p post.Post
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		http.Error(w, `{"error":"bad request"}`, http.StatusBadRequest)
		return
	}

	u, ok := middleware.GetUser(r.Context())
	if !ok {
		http.Error(w, `{"error":"auth error"}`, http.StatusUnauthorized)
		return
	}

	p.ID = uuid.NewString()
	p.Score = 0
	p.Author = &post.Author{ID: u.ID, Username: u.Username}
	p.Created = time.Now()
	p.Votes = make([]*post.Vote, 0)
	p.Comments = make([]*post.Comment, 0)
	p.Vote(u.ID, 1)

	ctx := r.Context()
	newPost, err := h.repo.Add(ctx, &p)
	if err != nil {
		log.Error("Failed to add post", "err", err)
		http.Error(w, `{"error":"db error"}`, http.StatusInternalServerError)
		return
	}

	// Сохраняем начальный голос в БД
	if err = h.repo.SetVote(ctx, newPost.ID, u.ID, 1); err != nil {
		log.Error("Failed to set initial vote", "err", err)
	}

	newPost.CalculateUpvotePercentage()
	writeJSON(w, http.StatusCreated, newPost)
}

func (h *PostHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	log := LoggerFromContext(r.Context())
	ctx := r.Context()
	postID := r.PathValue("POST_ID")

	p, err := h.repo.GetByID(ctx, postID)
	if err != nil {
		log.Error("Post not found", "postID", postID, "err", err)
		http.Error(w, `{"error":"post not found"}`, http.StatusNotFound)
		return
	}

	// IncrementViews — пишем асинхронно, не блокируем ответ
	go func() {
		if err := h.repo.IncrementViews(context.Background(), postID); err != nil {
			log.Error("Failed to increment views", "postID", postID, "err", err)
		}
	}()

	p.Views++ // для немедленного ответа клиенту
	p.CalculateUpvotePercentage()
	writeJSON(w, http.StatusOK, p)
}

func (h *PostHandler) ListByCategory(w http.ResponseWriter, r *http.Request) {
	log := LoggerFromContext(r.Context())
	category := r.PathValue("CATEGORY_NAME")

	posts, err := h.repo.GetByCategory(r.Context(), category)
	if err != nil {
		log.Error("Failed to fetch posts by category", "category", category, "err", err)
		http.Error(w, `{"error":"db error"}`, http.StatusInternalServerError)
		return
	}
	for _, p := range posts {
		p.CalculateUpvotePercentage()
	}
	writeJSON(w, http.StatusOK, posts)
}

func (h *PostHandler) ListByUser(w http.ResponseWriter, r *http.Request) {
	log := LoggerFromContext(r.Context())
	userLogin := r.PathValue("USER_LOGIN")

	posts, err := h.repo.GetByAuthor(r.Context(), userLogin)
	if err != nil {
		log.Error("Failed to fetch posts by author", "userLogin", userLogin, "err", err)
		http.Error(w, `{"error":"db error"}`, http.StatusInternalServerError)
		return
	}
	for _, p := range posts {
		p.CalculateUpvotePercentage()
	}
	sort.Slice(posts, func(i, j int) bool {
		return posts[i].Created.After(posts[j].Created)
	})
	writeJSON(w, http.StatusOK, posts)
}

func (h *PostHandler) AddComment(w http.ResponseWriter, r *http.Request) {
	log := LoggerFromContext(r.Context())
	ctx := r.Context()
	postID := r.PathValue("POST_ID")

	p, err := h.repo.GetByID(ctx, postID)
	if err != nil {
		http.Error(w, `{"error":"post not found"}`, http.StatusNotFound)
		return
	}

	var body struct {
		Comment string `json:"comment"`
	}
	if err = json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, `{"error":"bad request"}`, http.StatusBadRequest)
		return
	}

	u, ok := middleware.GetUser(ctx)
	if !ok {
		http.Error(w, `{"error":"auth error"}`, http.StatusUnauthorized)
		return
	}

	author := &post.Author{ID: u.ID, Username: u.Username}
	comment := p.AddComment(author, body.Comment)

	if err = h.repo.AddComment(ctx, postID, comment); err != nil {
		log.Error("Failed to save comment", "postID", postID, "err", err)
		http.Error(w, `{"error":"db error"}`, http.StatusInternalServerError)
		return
	}

	p.CalculateUpvotePercentage()
	writeJSON(w, http.StatusCreated, p)
}

func (h *PostHandler) DeleteComment(w http.ResponseWriter, r *http.Request) {
	log := LoggerFromContext(r.Context())
	ctx := r.Context()
	postID := r.PathValue("POST_ID")
	commentID := r.PathValue("COMMENT_ID")

	p, err := h.repo.GetByID(ctx, postID)
	if err != nil {
		http.Error(w, `{"error":"post not found"}`, http.StatusNotFound)
		return
	}

	u, ok := middleware.GetUser(ctx)
	if !ok {
		http.Error(w, `{"error":"auth error"}`, http.StatusUnauthorized)
		return
	}

	var commentAuthorID string
	for _, c := range p.Comments {
		if c.ID == commentID {
			commentAuthorID = c.Author.ID
			break
		}
	}
	if commentAuthorID == "" {
		http.Error(w, `{"error":"comment not found"}`, http.StatusNotFound)
		return
	}
	if u.ID != commentAuthorID {
		http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
		return
	}

	if err = p.RemoveComment(commentID); err != nil {
		http.Error(w, `{"error":"comment not found"}`, http.StatusNotFound)
		return
	}

	if err = h.repo.DeleteComment(ctx, postID, commentID); err != nil {
		log.Error("Failed to delete comment from DB", "commentID", commentID, "err", err)
		http.Error(w, `{"error":"db error"}`, http.StatusInternalServerError)
		return
	}

	p.CalculateUpvotePercentage()
	writeJSON(w, http.StatusOK, p)
}

func (h *PostHandler) Upvote(w http.ResponseWriter, r *http.Request) {
	h.vote(w, r, 1)
}

func (h *PostHandler) Downvote(w http.ResponseWriter, r *http.Request) {
	h.vote(w, r, -1)
}

func (h *PostHandler) Unvote(w http.ResponseWriter, r *http.Request) {
	h.vote(w, r, 0)
}

func (h *PostHandler) vote(w http.ResponseWriter, r *http.Request, voteValue int) {
	log := LoggerFromContext(r.Context())
	ctx := r.Context()
	postID := r.PathValue("POST_ID")

	u, ok := middleware.GetUser(ctx)
	if !ok {
		http.Error(w, `{"error":"auth error"}`, http.StatusUnauthorized)
		return
	}

	if err := h.repo.SetVote(ctx, postID, u.ID, voteValue); err != nil {
		log.Error("Failed to set vote", "postID", postID, "err", err)
		http.Error(w, `{"error":"db error"}`, http.StatusInternalServerError)
		return
	}

	p, err := h.repo.GetByID(ctx, postID)
	if err != nil {
		http.Error(w, `{"error":"post not found"}`, http.StatusNotFound)
		return
	}
	p.CalculateUpvotePercentage()
	writeJSON(w, http.StatusOK, p)
}

func (h *PostHandler) Delete(w http.ResponseWriter, r *http.Request) {
	log := LoggerFromContext(r.Context())
	ctx := r.Context()
	postID := r.PathValue("POST_ID")

	p, err := h.repo.GetByID(ctx, postID)
	if err != nil {
		http.Error(w, `{"error":"post not found"}`, http.StatusNotFound)
		return
	}

	u, ok := middleware.GetUser(ctx)
	if !ok {
		http.Error(w, `{"error":"auth error"}`, http.StatusUnauthorized)
		return
	}

	if p.Author == nil || u.ID != p.Author.ID {
		http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
		return
	}

	if err = h.repo.Delete(ctx, postID); err != nil {
		log.Error("Failed to delete post", "postID", postID, "err", err)
		http.Error(w, `{"error":"db error"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"message":"success"}`))
}

// -----------------------------------------------------------------------------
// Helpers
// -----------------------------------------------------------------------------

func LoggerFromContext(ctx context.Context) logger.Logger {
	if l, ok := ctx.Value("logger").(logger.Logger); ok {
		return l
	}
	return logger.NewSlogAdapter(slog.Default())
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	resp, err := json.Marshal(v)
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(resp)
}
