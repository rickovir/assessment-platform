package identity

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/assessment-platform/api/internal/platform"
	"github.com/assessment-platform/api/internal/platform/apperr"
)

// BcryptCost is the password hashing cost (spec: cost 12).
const BcryptCost = 12

// reuseGrace is how long after rotation an old refresh token is treated as a
// benign race (two tabs refreshing at once) rather than as theft.
const reuseGrace = 30 * time.Second

var errInvalidLogin = apperr.New(apperr.CodeUnauthorized, "invalid email or password")

var errInvalidSession = apperr.New(apperr.CodeUnauthorized, "session expired, sign in again")

// Service holds M1's business rules. It never reads *gin.Context.
type Service struct {
	repo       Repository
	signer     *tokenSigner
	refreshTTL time.Duration
	now        func() time.Time
	cost       int
	// dummyHash is compared against when an email is unknown, so a failed
	// login takes about as long whether or not the account exists.
	dummyHash []byte
}

// Option changes a Service default; tests use them.
type Option func(*Service)

// WithClock replaces time.Now.
func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

// WithBcryptCost lowers the bcrypt cost so unit tests run fast.
func WithBcryptCost(cost int) Option { return func(s *Service) { s.cost = cost } }

// NewService builds the service from the JWT and session settings in cfg.
func NewService(repo Repository, cfg platform.Config, opts ...Option) (*Service, error) {
	s := &Service{repo: repo, refreshTTL: cfg.RefreshTokenTTL, now: time.Now, cost: BcryptCost}
	for _, o := range opts {
		o(s)
	}
	signer, err := newTokenSigner(cfg.JWTKeys, cfg.AccessTokenTTL, func() time.Time { return s.now() })
	if err != nil {
		return nil, err
	}
	s.signer = signer
	if s.dummyHash, err = bcrypt.GenerateFromPassword([]byte("dummy password for timing"), s.cost); err != nil {
		return nil, fmt.Errorf("identity: dummy hash: %w", err)
	}
	return s, nil
}

// NormalizeEmail trims and lower-cases an email. The column is citext, so
// this only keeps stored values tidy.
func NormalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// Login checks email and password and starts a session.
func (s *Service) Login(ctx context.Context, email, password string) (Session, error) {
	creds, err := s.repo.GetCredentialsByEmail(ctx, NormalizeEmail(email))
	if apperr.Is(err, apperr.CodeNotFound) {
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(password))
		return Session{}, errInvalidLogin
	}
	if err != nil {
		return Session{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(creds.PasswordHash), []byte(password)) != nil {
		return Session{}, errInvalidLogin
	}

	ctx = WithPrincipal(ctx, Principal{UserID: creds.User.ID, CompanyID: creds.User.CompanyID})
	var sess Session
	err = s.repo.InTx(ctx, func(r Repository) error {
		now := s.now()
		if err := r.SetLastLogin(ctx, creds.User.ID, now); err != nil {
			return err
		}
		user := creds.User
		user.LastLoginAt = &now
		sess, err = s.startSession(ctx, r, user)
		return err
	})
	return sess, err
}

// Refresh rotates a refresh token: the old one is revoked and a new session
// is issued. Reusing a token that was rotated more than reuseGrace ago
// revokes every session of that user, since the token was probably stolen.
func (s *Service) Refresh(ctx context.Context, refreshToken string) (Session, error) {
	if refreshToken == "" {
		return Session{}, errInvalidSession
	}
	var sess Session
	var reused *RefreshTokenRecord
	err := s.repo.InTx(ctx, func(r Repository) error {
		rec, err := r.GetRefreshTokenForUpdate(ctx, hashRefreshToken(refreshToken))
		if apperr.Is(err, apperr.CodeNotFound) {
			return errInvalidSession
		}
		if err != nil {
			return err
		}
		now := s.now()
		if rec.RevokedAt != nil {
			if now.Sub(*rec.RevokedAt) > reuseGrace {
				reused = &rec
				return r.RevokeUserRefreshTokens(ctx, rec.UserID, now)
			}
			return errInvalidSession
		}
		if !now.Before(rec.ExpiresAt) {
			return errInvalidSession
		}
		if err := r.RevokeRefreshToken(ctx, rec.ID, now); err != nil {
			return err
		}
		ctx := WithPrincipal(ctx, Principal{UserID: rec.UserID, CompanyID: rec.CompanyID})
		user, err := r.GetUser(ctx, rec.UserID)
		if err != nil {
			return err
		}
		sess, err = s.startSession(ctx, r, user)
		return err
	})
	if err != nil {
		return Session{}, err
	}
	if reused != nil {
		slog.WarnContext(ctx, "refresh token reused; revoked all sessions of user",
			"user_id", reused.UserID.String(), "company_id", reused.CompanyID.String())
		return Session{}, errInvalidSession
	}
	return sess, nil
}

// Logout revokes the refresh token if it is known and active. It never
// fails for an unknown or empty token.
func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return nil
	}
	return s.repo.InTx(ctx, func(r Repository) error {
		rec, err := r.GetRefreshTokenForUpdate(ctx, hashRefreshToken(refreshToken))
		if apperr.Is(err, apperr.CodeNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		return r.RevokeRefreshToken(ctx, rec.ID, s.now())
	})
}

// Authenticate verifies an access token and returns its principal.
func (s *Service) Authenticate(token string) (Principal, error) {
	p, err := s.signer.Verify(token)
	if err != nil {
		return Principal{}, apperr.Wrap(err, apperr.CodeUnauthorized, "invalid or expired access token")
	}
	return p, nil
}

// Me returns the signed-in user and their company. A user deleted since the
// token was issued is unauthorized.
func (s *Service) Me(ctx context.Context) (Me, error) {
	p, err := PrincipalFromContext(ctx)
	if err != nil {
		return Me{}, err
	}
	user, err := s.repo.GetUser(ctx, p.UserID)
	if apperr.Is(err, apperr.CodeNotFound) {
		return Me{}, apperr.Wrap(err, apperr.CodeUnauthorized, "user no longer exists")
	}
	if err != nil {
		return Me{}, err
	}
	company, err := s.repo.GetCompany(ctx)
	if err != nil {
		return Me{}, err
	}
	return Me{User: user, Company: company}, nil
}

// UserByID returns a user of the context's company, or not_found. Used by
// the cross-company isolation tests.
func (s *Service) UserByID(ctx context.Context, id UserID) (User, error) {
	return s.repo.GetUser(ctx, id)
}

// SeedCompany creates a company and its first recruiter in one transaction.
// When in.Password is empty a random password is generated and returned.
func (s *Service) SeedCompany(ctx context.Context, in SeedInput) (Company, User, string, error) {
	in.CompanyName = strings.TrimSpace(in.CompanyName)
	in.AdminEmail = NormalizeEmail(in.AdminEmail)
	in.AdminName = strings.TrimSpace(in.AdminName)
	if in.CompanySlug == "" {
		in.CompanySlug = Slugify(in.CompanyName)
	}
	fields := map[string]string{}
	if in.CompanyName == "" {
		fields["name"] = "is required"
	}
	if !slugRe.MatchString(in.CompanySlug) || len(in.CompanySlug) > 63 {
		fields["slug"] = "must be lowercase letters, digits and single dashes"
	}
	if !strings.Contains(in.AdminEmail, "@") {
		fields["admin_email"] = "must be a valid email address"
	}
	password := in.Password
	if password == "" {
		var err error
		if password, err = randomPassword(); err != nil {
			return Company{}, User{}, "", err
		}
	}
	if len(password) < 10 || len(password) > 72 {
		fields["password"] = "must be 10 to 72 bytes"
	}
	if len(fields) > 0 {
		return Company{}, User{}, "", apperr.Validation(fields)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.cost)
	if err != nil {
		return Company{}, User{}, "", fmt.Errorf("hash password: %w", err)
	}

	var company Company
	var user User
	err = s.repo.InTx(ctx, func(r Repository) error {
		var err error
		if company, err = r.CreateCompany(ctx, in.CompanyName, in.CompanySlug); err != nil {
			return err
		}
		user, err = r.CreateUser(WithCompany(ctx, company.ID), in.AdminEmail, in.AdminName, string(hash))
		return err
	})
	if err != nil {
		return Company{}, User{}, "", err
	}
	return company, user, password, nil
}

func (s *Service) startSession(ctx context.Context, r Repository, user User) (Session, error) {
	company, err := r.GetCompany(WithCompany(ctx, user.CompanyID))
	if err != nil {
		return Session{}, err
	}
	access, accessExp, err := s.signer.Sign(Principal{UserID: user.ID, CompanyID: user.CompanyID})
	if err != nil {
		return Session{}, err
	}
	refresh, hash, err := newRefreshToken()
	if err != nil {
		return Session{}, err
	}
	refreshExp := s.now().Add(s.refreshTTL)
	if err := r.InsertRefreshToken(ctx, user.ID, hash, refreshExp); err != nil {
		return Session{}, err
	}
	return Session{
		AccessToken: access, AccessExpiresAt: accessExp,
		RefreshToken: refresh, RefreshExpiresAt: refreshExp,
		User: user, Company: company,
	}, nil
}

var (
	slugRe     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	nonSlugRun = regexp.MustCompile(`[^a-z0-9]+`)
)

// Slugify turns a company name into a URL-safe slug: "Acme Corp." -> "acme-corp".
func Slugify(name string) string {
	s := strings.Trim(nonSlugRun.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(s) > 63 {
		s = strings.TrimRight(s[:63], "-")
	}
	return s
}

func randomPassword() (string, error) {
	b := make([]byte, 15)
	if _, err := rand.Read(b); err != nil {
		return "", errors.Join(errors.New("generate password"), err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
