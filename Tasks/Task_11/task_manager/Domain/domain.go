package Domain

import (
	"errors"
	"time"
)

// Roles a user can have.
const (
	RoleAdmin       = "admin"
	RoleUser        = "user"
	ReminderPending = "pending"
	ReminderQueued  = "queued"
	ReminderSent    = "sent"
	ReminderFailed  = "failed"
)

// Task is the core task entity.
type Task struct {
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	Description    string    `json:"description"`
	DueDate        time.Time `json:"due_date"`
	Status         string    `json:"status"`
	ReminderStatus string    `json:"reminder_status"`
	OwnerID        string    `json:"owner_id,omitempty"` // set by the usecase from the authenticated user
}

// User is the core user entity. Password holds the bcrypt hash only.
type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Password string `json:"-"`
	Role     string `json:"role"`
}

// TokenPair is what /login and /refresh return.
// ExpiresIn is the access token lifetime in seconds.
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

// Domain errors. Controllers map these to HTTP status codes.
var (
	ErrInvalidToken       = errors.New("invalid or expired refresh token")
	ErrNotFound           = errors.New("not found")
	ErrInvalidInput       = errors.New("invalid input")
	ErrUsernameTaken      = errors.New("username already taken")
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrDuplicateUsername  = errors.New("username already exists")
)
