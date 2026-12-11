package identity

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/assessment-platform/api/db/sqlc"
	"github.com/assessment-platform/api/internal/platform"
	"github.com/assessment-platform/api/internal/platform/apperr"
)

// Repository is M1's data access. Methods that read company-owned rows take
// the company from CompanyFromContext, so they cannot be called unscoped.
// The two exceptions are sign-in (GetCredentialsByEmail) and refresh
// (GetRefreshTokenForUpdate), which find the company from the row.
type Repository interface {
	// InTx runs fn with a Repository bound to one transaction.
	InTx(ctx context.Context, fn func(Repository) error) error

	CreateCompany(ctx context.Context, name, slug string) (Company, error)
	// CreateUser creates a recruiter in the context's company.
	CreateUser(ctx context.Context, email, name, passwordHash string) (User, error)
	// GetCompany returns the context's company.
	GetCompany(ctx context.Context) (Company, error)
	// GetUser returns a user of the context's company.
	GetUser(ctx context.Context, id UserID) (User, error)
	GetCredentialsByEmail(ctx context.Context, email string) (Credentials, error)
	SetLastLogin(ctx context.Context, id UserID, at time.Time) error

	InsertRefreshToken(ctx context.Context, userID UserID, hash []byte, expiresAt time.Time) error
	GetRefreshTokenForUpdate(ctx context.Context, hash []byte) (RefreshTokenRecord, error)
	RevokeRefreshToken(ctx context.Context, id uuid.UUID, at time.Time) error
	RevokeUserRefreshTokens(ctx context.Context, userID UserID, at time.Time) error
}

type pgRepository struct {
	db *platform.DB // nil inside a transaction
	q  *sqlc.Queries
}

// NewRepository returns the Postgres repository.
func NewRepository(db *platform.DB) Repository {
	return &pgRepository{db: db, q: sqlc.New(db)}
}

func (r *pgRepository) InTx(ctx context.Context, fn func(Repository) error) error {
	if r.db == nil {
		return fn(r) // already in a transaction
	}
	return r.db.InTx(ctx, func(tx pgx.Tx) error {
		return fn(&pgRepository{q: r.q.WithTx(tx)})
	})
}

func (r *pgRepository) CreateCompany(ctx context.Context, name, slug string) (Company, error) {
	row, err := r.q.CreateCompany(ctx, sqlc.CreateCompanyParams{Name: name, Slug: slug})
	if err != nil {
		return Company{}, mapErr(err, "company")
	}
	return Company{ID: CompanyID(row.ID), Name: row.Name, Slug: row.Slug, CreatedAt: row.CreatedAt}, nil
}

func (r *pgRepository) CreateUser(ctx context.Context, email, name, passwordHash string) (User, error) {
	cid, err := CompanyFromContext(ctx)
	if err != nil {
		return User{}, err
	}
	row, err := r.q.CreateUser(ctx, sqlc.CreateUserParams{
		CompanyID: cid.UUID(), Email: email, PasswordHash: passwordHash, Name: name,
	})
	if err != nil {
		return User{}, mapErr(err, "user")
	}
	return User{
		ID: UserID(row.ID), CompanyID: CompanyID(row.CompanyID), Email: row.Email,
		Name: row.Name, LastLoginAt: row.LastLoginAt, CreatedAt: row.CreatedAt,
	}, nil
}

func (r *pgRepository) GetCompany(ctx context.Context) (Company, error) {
	cid, err := CompanyFromContext(ctx)
	if err != nil {
		return Company{}, err
	}
	row, err := r.q.GetCompany(ctx, cid.UUID())
	if err != nil {
		return Company{}, mapErr(err, "company")
	}
	return Company{ID: CompanyID(row.ID), Name: row.Name, Slug: row.Slug, CreatedAt: row.CreatedAt}, nil
}

func (r *pgRepository) GetUser(ctx context.Context, id UserID) (User, error) {
	cid, err := CompanyFromContext(ctx)
	if err != nil {
		return User{}, err
	}
	row, err := r.q.GetUserInCompany(ctx, sqlc.GetUserInCompanyParams{CompanyID: cid.UUID(), ID: id.UUID()})
	if err != nil {
		return User{}, mapErr(err, "user")
	}
	return User{
		ID: UserID(row.ID), CompanyID: CompanyID(row.CompanyID), Email: row.Email,
		Name: row.Name, LastLoginAt: row.LastLoginAt, CreatedAt: row.CreatedAt,
	}, nil
}

func (r *pgRepository) GetCredentialsByEmail(ctx context.Context, email string) (Credentials, error) {
	row, err := r.q.GetUserByEmail(ctx, email)
	if err != nil {
		return Credentials{}, mapErr(err, "user")
	}
	return Credentials{
		User: User{
			ID: UserID(row.ID), CompanyID: CompanyID(row.CompanyID), Email: row.Email,
			Name: row.Name, LastLoginAt: row.LastLoginAt, CreatedAt: row.CreatedAt,
		},
		PasswordHash: row.PasswordHash,
	}, nil
}

func (r *pgRepository) SetLastLogin(ctx context.Context, id UserID, at time.Time) error {
	return mapErr(r.q.SetLastLogin(ctx, sqlc.SetLastLoginParams{ID: id.UUID(), LastLoginAt: &at}), "user")
}

func (r *pgRepository) InsertRefreshToken(ctx context.Context, userID UserID, hash []byte, expiresAt time.Time) error {
	return mapErr(r.q.InsertRefreshToken(ctx, sqlc.InsertRefreshTokenParams{
		UserID: userID.UUID(), TokenHash: hash, ExpiresAt: expiresAt,
	}), "refresh token")
}

func (r *pgRepository) GetRefreshTokenForUpdate(ctx context.Context, hash []byte) (RefreshTokenRecord, error) {
	row, err := r.q.GetRefreshTokenForUpdate(ctx, hash)
	if err != nil {
		return RefreshTokenRecord{}, mapErr(err, "refresh token")
	}
	return RefreshTokenRecord{
		ID: row.ID, UserID: UserID(row.UserID), CompanyID: CompanyID(row.CompanyID),
		ExpiresAt: row.ExpiresAt, RevokedAt: row.RevokedAt,
	}, nil
}

func (r *pgRepository) RevokeRefreshToken(ctx context.Context, id uuid.UUID, at time.Time) error {
	return mapErr(r.q.RevokeRefreshToken(ctx, sqlc.RevokeRefreshTokenParams{ID: id, RevokedAt: &at}), "refresh token")
}

func (r *pgRepository) RevokeUserRefreshTokens(ctx context.Context, userID UserID, at time.Time) error {
	return mapErr(r.q.RevokeUserRefreshTokens(ctx, sqlc.RevokeUserRefreshTokensParams{
		UserID: userID.UUID(), RevokedAt: &at,
	}), "refresh token")
}

// mapErr turns "no rows" into not_found and unique violations into conflict.
func mapErr(err error, what string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.Wrap(err, apperr.CodeNotFound, what+" not found")
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
		return apperr.Wrap(err, apperr.CodeConflict, what+" already exists")
	}
	return err
}
