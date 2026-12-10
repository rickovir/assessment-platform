package identity

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/assessment-platform/api/internal/platform/apperr"
)

// fakeRepo is an in-memory Repository for unit tests. It enforces the same
// company scoping as the Postgres repository.
type fakeRepo struct {
	mu        sync.Mutex
	companies map[CompanyID]Company
	users     map[UserID]User
	hashes    map[UserID]string
	tokens    map[string]*fakeToken // key: string(hash)
}

type fakeToken struct {
	id        uuid.UUID
	userID    UserID
	expiresAt time.Time
	revokedAt *time.Time
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		companies: map[CompanyID]Company{},
		users:     map[UserID]User{},
		hashes:    map[UserID]string{},
		tokens:    map[string]*fakeToken{},
	}
}

func (f *fakeRepo) InTx(_ context.Context, fn func(Repository) error) error { return fn(f) }

func (f *fakeRepo) CreateCompany(_ context.Context, name, slug string) (Company, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.companies {
		if c.Slug == slug {
			return Company{}, apperr.New(apperr.CodeConflict, "company already exists")
		}
	}
	c := Company{ID: CompanyID(uuid.Must(uuid.NewV7())), Name: name, Slug: slug}
	f.companies[c.ID] = c
	return c, nil
}

func (f *fakeRepo) CreateUser(ctx context.Context, email, name, hash string) (User, error) {
	cid, err := CompanyFromContext(ctx)
	if err != nil {
		return User{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if u.Email == email {
			return User{}, apperr.New(apperr.CodeConflict, "user already exists")
		}
	}
	u := User{ID: UserID(uuid.Must(uuid.NewV7())), CompanyID: cid, Email: email, Name: name}
	f.users[u.ID] = u
	f.hashes[u.ID] = hash
	return u, nil
}

func (f *fakeRepo) GetCompany(ctx context.Context) (Company, error) {
	cid, err := CompanyFromContext(ctx)
	if err != nil {
		return Company{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.companies[cid]
	if !ok {
		return Company{}, apperr.New(apperr.CodeNotFound, "company not found")
	}
	return c, nil
}

func (f *fakeRepo) GetUser(ctx context.Context, id UserID) (User, error) {
	cid, err := CompanyFromContext(ctx)
	if err != nil {
		return User{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.users[id]
	if !ok || u.CompanyID != cid {
		return User{}, apperr.New(apperr.CodeNotFound, "user not found")
	}
	return u, nil
}

func (f *fakeRepo) GetCredentialsByEmail(_ context.Context, email string) (Credentials, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if u.Email == email {
			return Credentials{User: u, PasswordHash: f.hashes[u.ID]}, nil
		}
	}
	return Credentials{}, apperr.New(apperr.CodeNotFound, "user not found")
}

func (f *fakeRepo) SetLastLogin(_ context.Context, id UserID, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.users[id]
	u.LastLoginAt = &at
	f.users[id] = u
	return nil
}

func (f *fakeRepo) InsertRefreshToken(_ context.Context, userID UserID, hash []byte, exp time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokens[string(hash)] = &fakeToken{id: uuid.Must(uuid.NewV7()), userID: userID, expiresAt: exp}
	return nil
}

func (f *fakeRepo) GetRefreshTokenForUpdate(_ context.Context, hash []byte) (RefreshTokenRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	tok, ok := f.tokens[string(hash)]
	if !ok {
		return RefreshTokenRecord{}, apperr.New(apperr.CodeNotFound, "refresh token not found")
	}
	return RefreshTokenRecord{
		ID: tok.id, UserID: tok.userID, CompanyID: f.users[tok.userID].CompanyID,
		ExpiresAt: tok.expiresAt, RevokedAt: tok.revokedAt,
	}, nil
}

func (f *fakeRepo) RevokeRefreshToken(_ context.Context, id uuid.UUID, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, tok := range f.tokens {
		if tok.id == id && tok.revokedAt == nil {
			tok.revokedAt = &at
		}
	}
	return nil
}

func (f *fakeRepo) RevokeUserRefreshTokens(_ context.Context, userID UserID, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, tok := range f.tokens {
		if tok.userID == userID && tok.revokedAt == nil {
			tok.revokedAt = &at
		}
	}
	return nil
}

func (f *fakeRepo) activeTokens(userID UserID) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, tok := range f.tokens {
		if tok.userID == userID && tok.revokedAt == nil {
			n++
		}
	}
	return n
}
