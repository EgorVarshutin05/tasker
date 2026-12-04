package model

import "errors"

type User struct {
	ID           int64  `json:"id"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	PasswordHash []byte `json:"-"`
}
type Task struct {
	ID          int64  `json:"id"`
	OwnerID     int64  `json:"owner_id"`
	ProjectID   *int64 `json:"project_id"`
	AssigneeID  *int64 `json:"assignee_id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Priority    string `json:"priority"`
	DueDate     string `json:"due_date"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}
type TaskInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Priority    string `json:"priority"`
	DueDate     string `json:"due_date"`
	ProjectID   *int64 `json:"project_id"`
	AssigneeID  *int64 `json:"assignee_id"`
}
type TaskFilter struct {
	Query, Status, Priority, DueBefore, DueAfter, Sort, Direction string
	ProjectID                                                     int64
	Personal                                                      bool
	Page, Limit                                                   int
}
type TaskPage struct {
	Items []Task `json:"items"`
	Total int    `json:"total"`
	Page  int    `json:"page"`
	Limit int    `json:"limit"`
}
type Project struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	OwnerID int64  `json:"owner_id"`
	Role    string `json:"role"`
}
type Member struct {
	UserID int64  `json:"user_id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Role   string `json:"role"`
}
type Comment struct {
	ID         int64  `json:"id"`
	TaskID     int64  `json:"task_id"`
	AuthorID   int64  `json:"author_id"`
	AuthorName string `json:"author_name"`
	Body       string `json:"body"`
	CreatedAt  string `json:"created_at"`
}

var (
	ErrInput      = errors.New("validation")
	ErrNotFound   = errors.New("not_found")
	ErrForbidden  = errors.New("forbidden")
	ErrAuth       = errors.New("unauthorized")
	ErrConflict   = errors.New("conflict")
	ErrTransition = errors.New("transition")
	ErrStorage    = errors.New("storage")
)
