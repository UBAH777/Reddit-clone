package post

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"time"

	"redditclone/internal/logger"

	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

type Post struct {
	ID               string     `json:"id"`
	Title            string     `json:"title"`
	URL              string     `json:"url,omitempty"`
	Author           *Author    `json:"author"`
	Category         string     `json:"category"`
	Score            int        `json:"score"`
	Votes            []*Vote    `json:"votes"`
	Comments         []*Comment `json:"comments"`
	Created          time.Time  `json:"created"`
	Views            int        `json:"views"`
	Type             string     `json:"type"`
	Text             string     `json:"text,omitempty"`
	UpvotePercentage int        `json:"upvotePercentage"`
}

type PostStorageManager struct {
	db     *sql.DB
	logger logger.Logger
}

func NewPostStorageManager(l logger.Logger) *PostStorageManager {
	return &PostStorageManager{
		logger: l.With("component", "post-db"),
	}
}

func (mngr *PostStorageManager) InitDB(host string, port int, user, password, dbname string) error {
	mngr.logger.Info("Connecting to postgres (posts)...")
	dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
		host, port, user, password, dbname)

	var err error
	mngr.db, err = sql.Open("postgres", dsn)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	mngr.db.SetMaxOpenConns(20)
	mngr.db.SetMaxIdleConns(20)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err = mngr.db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping db: %w", err)
	}

	mngr.logger.Info("Connected to postgres (posts)")
	return nil
}

type stringArray []string

func (a stringArray) Value() (driver.Value, error) {
	if len(a) == 0 {
		return "{}", nil
	}
	elems := make([]string, len(a))
	for i, s := range a {
		elems[i] = `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
	}
	return "{" + strings.Join(elems, ",") + "}", nil
}

const selectPostsBase = `
	SELECT
		p.id, p.title,
		COALESCE(p.post_url,''), COALESCE(p.postbody,''),
		p.category, p.score, p.views, p.post_type, p.upvote_percentage, p.created_at,
		u.id, u.username
	FROM posts p
	JOIN users u ON u.id = p.author_id
`

func (mngr *PostStorageManager) GetAll(ctx context.Context) ([]*Post, error) {
	rows, err := mngr.db.QueryContext(ctx, selectPostsBase+" ORDER BY p.score DESC")
	if err != nil {
		return nil, fmt.Errorf("query posts: %w", err)
	}
	return mngr.scanPostsWithDetails(ctx, rows)
}

func (mngr *PostStorageManager) GetByCategory(ctx context.Context, category string) ([]*Post, error) {
	rows, err := mngr.db.QueryContext(ctx,
		selectPostsBase+" WHERE p.category = $1 ORDER BY p.score DESC", category)
	if err != nil {
		return nil, fmt.Errorf("query posts by category: %w", err)
	}
	return mngr.scanPostsWithDetails(ctx, rows)
}

func (mngr *PostStorageManager) GetByAuthor(ctx context.Context, username string) ([]*Post, error) {
	rows, err := mngr.db.QueryContext(ctx,
		selectPostsBase+" WHERE u.username = $1 ORDER BY p.created_at DESC", username)
	if err != nil {
		return nil, fmt.Errorf("query posts by author: %w", err)
	}
	return mngr.scanPostsWithDetails(ctx, rows)
}

func (mngr *PostStorageManager) GetByID(ctx context.Context, id string) (*Post, error) {
	row := mngr.db.QueryRowContext(ctx, selectPostsBase+" WHERE p.id = $1", id)

	p := &Post{Author: &Author{}}
	var url, text string
	err := row.Scan(
		&p.ID, &p.Title, &url, &text,
		&p.Category, &p.Score, &p.Views, &p.Type, &p.UpvotePercentage, &p.Created,
		&p.Author.ID, &p.Author.Username,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("post not found")
	}
	if err != nil {
		return nil, fmt.Errorf("scan post: %w", err)
	}
	p.URL = url
	p.Text = text

	if p.Comments, err = mngr.fetchComments(ctx, p.ID); err != nil {
		return nil, err
	}
	if p.Votes, err = mngr.fetchVotes(ctx, p.ID); err != nil {
		return nil, err
	}
	return p, nil
}

func (mngr *PostStorageManager) scanPostsWithDetails(ctx context.Context, rows *sql.Rows) ([]*Post, error) {
	defer rows.Close()

	posts := make([]*Post, 0)
	index := make(map[string]*Post)

	for rows.Next() {
		p := &Post{Author: &Author{}, Comments: make([]*Comment, 0), Votes: make([]*Vote, 0)}
		var url, text string
		if err := rows.Scan(
			&p.ID, &p.Title, &url, &text,
			&p.Category, &p.Score, &p.Views, &p.Type, &p.UpvotePercentage, &p.Created,
			&p.Author.ID, &p.Author.Username,
		); err != nil {
			return nil, fmt.Errorf("scan post row: %w", err)
		}
		p.URL = url
		p.Text = text
		posts = append(posts, p)
		index[p.ID] = p
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(posts) == 0 {
		return posts, nil
	}

	ids := make(stringArray, len(posts))
	for i, p := range posts {
		ids[i] = p.ID
	}

	commRows, err := mngr.db.QueryContext(ctx, `
		SELECT c.id, c.post_id, c.body, c.created_at, u.id, u.username
		FROM comments c
		JOIN users u ON u.id = c.author_id
		WHERE c.post_id = ANY($1)
		ORDER BY c.created_at ASC
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("fetch comments batch: %w", err)
	}
	defer commRows.Close()
	for commRows.Next() {
		c := &Comment{Author: &Author{}}
		var postID string
		if err := commRows.Scan(&c.ID, &postID, &c.Body, &c.Created, &c.Author.ID, &c.Author.Username); err != nil {
			return nil, fmt.Errorf("scan comment: %w", err)
		}
		if p, ok := index[postID]; ok {
			p.Comments = append(p.Comments, c)
		}
	}
	if err := commRows.Err(); err != nil {
		return nil, err
	}

	voteRows, err := mngr.db.QueryContext(ctx,
		"SELECT post_id, user_id, vote_value FROM votes WHERE post_id = ANY($1)", ids)
	if err != nil {
		return nil, fmt.Errorf("fetch votes batch: %w", err)
	}
	defer voteRows.Close()
	for voteRows.Next() {
		var postID, userID string
		var value int
		if err := voteRows.Scan(&postID, &userID, &value); err != nil {
			return nil, fmt.Errorf("scan vote: %w", err)
		}
		if p, ok := index[postID]; ok {
			p.Votes = append(p.Votes, &Vote{User: userID, Vote: value})
		}
	}
	return posts, voteRows.Err()
}

func (mngr *PostStorageManager) fetchComments(ctx context.Context, postID string) ([]*Comment, error) {
	rows, err := mngr.db.QueryContext(ctx, `
		SELECT c.id, c.body, c.created_at, u.id, u.username
		FROM comments c
		JOIN users u ON u.id = c.author_id
		WHERE c.post_id = $1
		ORDER BY c.created_at ASC
	`, postID)
	if err != nil {
		return nil, fmt.Errorf("fetch comments: %w", err)
	}
	defer rows.Close()

	comments := make([]*Comment, 0)
	for rows.Next() {
		c := &Comment{Author: &Author{}}
		if err := rows.Scan(&c.ID, &c.Body, &c.Created, &c.Author.ID, &c.Author.Username); err != nil {
			return nil, fmt.Errorf("scan comment: %w", err)
		}
		comments = append(comments, c)
	}
	return comments, rows.Err()
}

func (mngr *PostStorageManager) fetchVotes(ctx context.Context, postID string) ([]*Vote, error) {
	rows, err := mngr.db.QueryContext(ctx,
		"SELECT user_id, vote_value FROM votes WHERE post_id = $1", postID)
	if err != nil {
		return nil, fmt.Errorf("fetch votes: %w", err)
	}
	defer rows.Close()

	votes := make([]*Vote, 0)
	for rows.Next() {
		var userID string
		var value int
		if err := rows.Scan(&userID, &value); err != nil {
			return nil, fmt.Errorf("scan vote: %w", err)
		}
		votes = append(votes, &Vote{User: userID, Vote: value})
	}
	return votes, rows.Err()
}

func (mngr *PostStorageManager) Add(ctx context.Context, post *Post) (*Post, error) {
	_, err := mngr.db.ExecContext(ctx, `
		INSERT INTO posts
			(id, title, post_url, postbody, author_id, category, score, views, post_type, upvote_percentage, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
	`, post.ID, post.Title, post.URL, post.Text,
		post.Author.ID, post.Category, post.Score, post.Views,
		post.Type, post.UpvotePercentage, time.Now(),
	)
	if err != nil {
		return nil, fmt.Errorf("insert post: %w", err)
	}
	return post, nil
}

func (mngr *PostStorageManager) Delete(ctx context.Context, id string) error {
	_, err := mngr.db.ExecContext(ctx, "DELETE FROM posts WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("delete post: %w", err)
	}
	return nil
}

func (mngr *PostStorageManager) AddComment(ctx context.Context, postID string, comment *Comment) error {
	_, err := mngr.db.ExecContext(ctx, `
		INSERT INTO comments (id, post_id, author_id, body, created_at)
		VALUES ($1,$2,$3,$4,$5)
	`, comment.ID, postID, comment.Author.ID, comment.Body, comment.Created)
	if err != nil {
		return fmt.Errorf("insert comment: %w", err)
	}
	return nil
}

func (mngr *PostStorageManager) DeleteComment(ctx context.Context, postID, commentID string) error {
	_, err := mngr.db.ExecContext(ctx,
		"DELETE FROM comments WHERE id = $1 AND post_id = $2", commentID, postID)
	if err != nil {
		return fmt.Errorf("delete comment: %w", err)
	}
	return nil
}

func (mngr *PostStorageManager) SetVote(ctx context.Context, postID, userID string, value int) error {
	var oldValue int
	err := mngr.db.QueryRowContext(
		ctx,
		"SELECT vote_value FROM votes WHERE post_id = $1 AND user_id = $2",
		postID,
		userID,
	).Scan(&oldValue)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("get old vote: %w", err)
	}

	if value == 0 {
		if _, err := mngr.db.ExecContext(ctx,
			"DELETE FROM votes WHERE post_id = $1 AND user_id = $2", postID, userID); err != nil {
			return fmt.Errorf("delete vote: %w", err)
		}
	} else {
		if _, err := mngr.db.ExecContext(ctx, `
			INSERT INTO votes (post_id, user_id, vote_value)
			VALUES ($1, $2, $3)
			ON CONFLICT (post_id, user_id) DO UPDATE SET vote_value = $3, updated_at = NOW()
		`, postID, userID, value); err != nil {
			return fmt.Errorf("upsert vote: %w", err)
		}
	}

	_, err = mngr.db.ExecContext(ctx, `
		UPDATE posts SET
			score = score + $2,
			upvote_percentage = (
				SELECT CASE WHEN COUNT(*) = 0 THEN 0
					ELSE (COUNT(*) FILTER (WHERE vote_value = 1) * 100 / COUNT(*))
				END
				FROM votes WHERE post_id = $1
			)
		WHERE id = $1
	`, postID)
	if err != nil {
		return fmt.Errorf("recalc post score: %w", err)
	}
	return nil
}

func (mngr *PostStorageManager) IncrementViews(ctx context.Context, postID string) error {
	_, err := mngr.db.ExecContext(ctx,
		"UPDATE posts SET views = views + 1 WHERE id = $1", postID)
	if err != nil {
		return fmt.Errorf("increment views: %w", err)
	}
	return nil
}

func (p *Post) Vote(userID string, vote int) {
	for i, v := range p.Votes {
		if v.User == userID {
			p.Score -= v.Vote
			if vote == 0 {
				p.Votes = append(p.Votes[:i], p.Votes[i+1:]...)
			} else {
				p.Score += vote
				v.Vote = vote
			}
			p.CalculateUpvotePercentage()
			return
		}
	}
	if vote != 0 {
		p.Score += vote
		p.Votes = append(p.Votes, &Vote{User: userID, Vote: vote})
		p.CalculateUpvotePercentage()
	}
}

func (p *Post) AddComment(author *Author, body string) *Comment {
	c := &Comment{
		ID:      uuid.NewString(),
		Author:  author,
		Body:    body,
		Created: time.Now(),
	}
	p.Comments = append(p.Comments, c)
	return c
}

func (p *Post) RemoveComment(commentID string) error {
	for i, c := range p.Comments {
		if c.ID == commentID {
			p.Comments = append(p.Comments[:i], p.Comments[i+1:]...)
			return nil
		}
	}
	return errors.New("comment not found")
}

func (p *Post) CalculateUpvotePercentage() {
	total := len(p.Votes)
	if total == 0 {
		p.UpvotePercentage = 0
		return
	}
	upvotes := 0
	for _, v := range p.Votes {
		if v.Vote == 1 {
			upvotes++
		}
	}
	p.UpvotePercentage = (upvotes * 100) / total
}
