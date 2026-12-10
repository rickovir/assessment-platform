// Package identity is M1 Identity and Tenancy: recruiter sign-in, session
// renewal, the current user, and the company scope every other module's
// repositories read with CompanyFromContext.
package identity

import (
	"time"

	"github.com/google/uuid"
)

// CompanyID identifies a company. Every company-owned row carries one.
type CompanyID uuid.UUID

// UUID returns the ID as a uuid.UUID, for sqlc parameters.
func (id CompanyID) UUID() uuid.UUID { return uuid.UUID(id) }

func (id CompanyID) String() string { return uuid.UUID(id).String() }

// UserID identifies a recruiter.
type UserID uuid.UUID

// UUID returns the ID as a uuid.UUID, for sqlc parameters.
func (id UserID) UUID() uuid.UUID { return uuid.UUID(id) }

func (id UserID) String() string { return uuid.UUID(id).String() }

// MarshalText renders the ID as a UUID string in JSON.
func (id CompanyID) MarshalText() ([]byte, error) { return uuid.UUID(id).MarshalText() }

// MarshalText renders the ID as a UUID string in JSON.
func (id UserID) MarshalText() ([]byte, error) { return uuid.UUID(id).MarshalText() }

// Company is a customer account.
type Company struct {
	ID        CompanyID `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	CreatedAt time.Time `json:"-"`
}

// User is a recruiter. It never carries the password hash.
type User struct {
	ID          UserID     `json:"id"`
	CompanyID   CompanyID  `json:"-"`
	Email       string     `json:"email"`
	Name        string     `json:"name"`
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   time.Time  `json:"-"`
}

// Credentials is a user together with the stored password hash, used only
// while signing in.
type Credentials struct {
	User         User
	PasswordHash string
}

// RefreshTokenRecord is a stored refresh token, found by its hash.
type RefreshTokenRecord struct {
	ID        uuid.UUID
	UserID    UserID
	CompanyID CompanyID
	ExpiresAt time.Time
	RevokedAt *time.Time
}

// Session is what login and refresh produce: an access token for API calls
// and a refresh token the handler stores in an httpOnly cookie.
type Session struct {
	AccessToken      string
	AccessExpiresAt  time.Time
	RefreshToken     string
	RefreshExpiresAt time.Time
	User             User
	Company          Company
}

// Me is the signed-in user and their company.
type Me struct {
	User    User    `json:"user"`
	Company Company `json:"company"`
}

// LoginRequest is the body of POST /auth/login. bcrypt reads at most 72
// bytes, so longer passwords are refused rather than silently truncated.
type LoginRequest struct {
	Email    string `json:"email" binding:"required,email,max=254"`
	Password string `json:"password" binding:"required,max=72"`
}

// SessionResponse is the body of login and refresh (AuthSession in openapi.yaml).
type SessionResponse struct {
	AccessToken string  `json:"access_token"`
	TokenType   string  `json:"token_type"`
	ExpiresIn   int     `json:"expires_in"`
	User        User    `json:"user"`
	Company     Company `json:"company"`
}

// SeedInput creates a company and its first recruiter (`app seed company`).
type SeedInput struct {
	CompanyName string
	CompanySlug string // derived from CompanyName when empty
	AdminEmail  string
	AdminName   string
	Password    string
}
