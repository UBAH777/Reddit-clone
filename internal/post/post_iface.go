package post

import "context"

type PostStorage interface {
	GetAll(ctx context.Context) ([]*Post, error)
	GetByID(ctx context.Context, id string) (*Post, error)
	GetByCategory(ctx context.Context, category string) ([]*Post, error)
	GetByAuthor(ctx context.Context, authorUsername string) ([]*Post, error)
	Add(ctx context.Context, post *Post) (*Post, error)
	Delete(ctx context.Context, id string) error

	AddComment(ctx context.Context, postID string, comment *Comment) error
	DeleteComment(ctx context.Context, postID, commentID string) error
	SetVote(ctx context.Context, postID, userID string, value int) error
	IncrementViews(ctx context.Context, postID string) error
}
