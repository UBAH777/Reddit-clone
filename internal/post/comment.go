package post

import "time"

type Comment struct {
	ID      string    `json:"id"`
	Author  *Author   `json:"author"`
	Body    string    `json:"body"`
	Created time.Time `json:"created"`
}

type StoredComment struct {
	ID         string
	Post_id    string
	Author_id  string
	Body       string
	Created_at time.Time
}
