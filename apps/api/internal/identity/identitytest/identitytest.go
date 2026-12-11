// Package identitytest holds M1's shared integration-test helpers. Every
// module's integration tests use AssertCompanyIsolation to prove that a
// company cannot read another company's rows (spec: FR-02, Modules rule 5).
//
//	func TestModulesAreCompanyScoped(t *testing.T) {
//		cfg, db := pgtest.Start(t)
//		svc := library.NewService(library.NewRepository(db))
//		identitytest.AssertCompanyIsolation(t, cfg, db, identitytest.Case{
//			Name: "module",
//			Create: func(ctx context.Context) (string, error) {
//				m, err := svc.CreateModule(ctx, library.CreateModule{Name: "Go basics"})
//				return m.ID.String(), err
//			},
//			Read: func(ctx context.Context, id string) error {
//				_, err := svc.GetModule(ctx, uuid.MustParse(id))
//				return err
//			},
//		})
//	}
//
// Import it only from _test.go files.
package identitytest

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/platform"
	"github.com/assessment-platform/api/internal/platform/apperr"
)

// Password is the password of every tenant recruiter made here.
const Password = "correct horse battery staple"

// Tenant is a seeded company with one recruiter.
type Tenant struct {
	Company identity.Company
	User    identity.User
	Email   string
	// Ctx is a background context scoped to this tenant, as RequireRecruiter
	// would scope a request.
	Ctx context.Context
	// AccessToken is a valid Bearer token for this tenant's recruiter.
	AccessToken string
}

// Service returns an identity service on db with a fast bcrypt cost.
func Service(t testing.TB, cfg platform.Config, db *platform.DB) *identity.Service {
	t.Helper()
	svc, err := identity.NewService(identity.NewRepository(db), cfg, identity.WithBcryptCost(bcrypt.MinCost))
	require.NoError(t, err)
	return svc
}

// NewTenant seeds a company named after label (plus a random suffix) and its
// recruiter, signs in and returns everything a test needs to act as them.
func NewTenant(t testing.TB, svc *identity.Service, label string) Tenant {
	t.Helper()
	ctx := context.Background()
	suffix := strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	email := label + "-" + suffix + "@example.test"
	company, user, _, err := svc.SeedCompany(ctx, identity.SeedInput{
		CompanyName: label + " " + suffix, AdminEmail: email, AdminName: label + " recruiter", Password: Password,
	})
	require.NoError(t, err)
	sess, err := svc.Login(ctx, email, Password)
	require.NoError(t, err)
	return Tenant{
		Company:     company,
		User:        user,
		Email:       email,
		Ctx:         identity.WithPrincipal(ctx, identity.Principal{UserID: user.ID, CompanyID: company.ID}),
		AccessToken: sess.AccessToken,
	}
}

// Case is one company-owned resource for AssertCompanyIsolation.
type Case struct {
	// Name labels the resource in failure messages, e.g. "module".
	Name string
	// Create makes the resource as the company in ctx and returns its ID.
	Create func(ctx context.Context) (string, error)
	// Read fetches the resource by ID as the company in ctx. It must return
	// an *apperr.Error with code not_found when the row is not visible.
	Read func(ctx context.Context, id string) error
}

// AssertCompanyIsolation seeds companies A and B, creates the resource as A
// and checks that A can read it, B gets not_found (never forbidden, so
// existence does not leak), and a context with no company is refused.
func AssertCompanyIsolation(t *testing.T, cfg platform.Config, db *platform.DB, c Case) {
	t.Helper()
	svc := Service(t, cfg, db)
	a := NewTenant(t, svc, "company-a")
	b := NewTenant(t, svc, "company-b")

	id, err := c.Create(a.Ctx)
	require.NoError(t, err, "create %s as company A", c.Name)

	assert.NoError(t, c.Read(a.Ctx, id), "company A reads its own %s", c.Name)
	err = c.Read(b.Ctx, id)
	assert.Truef(t, apperr.Is(err, apperr.CodeNotFound),
		"company B reading company A's %s must get not_found, got %v", c.Name, err)
	err = c.Read(context.Background(), id)
	assert.Truef(t, apperr.Is(err, apperr.CodeUnauthorized),
		"reading %s with no company in context must get unauthorized, got %v", c.Name, err)
}

// HTTPCase is one company-owned resource reached over HTTP.
type HTTPCase struct {
	Name string
	// Create makes the resource as the company in ctx and returns its ID.
	Create func(ctx context.Context) (string, error)
	// Path is the GET path that reads it, e.g. "/api/v1/modules/" + id.
	Path func(id string) string
}

// AssertHTTPCompanyIsolation is AssertCompanyIsolation through the router:
// A's token gets 200, B's token gets 404, no token gets 401.
func AssertHTTPCompanyIsolation(t *testing.T, cfg platform.Config, db *platform.DB, h http.Handler, c HTTPCase) {
	t.Helper()
	svc := Service(t, cfg, db)
	a := NewTenant(t, svc, "company-a")
	b := NewTenant(t, svc, "company-b")
	id, err := c.Create(a.Ctx)
	require.NoError(t, err, "create %s as company A", c.Name)

	get := func(token string) (int, string) {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, c.Path(id), nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var body apperr.Body
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, string(body.Error.Code)
	}
	status, _ := get(a.AccessToken)
	assert.Equal(t, http.StatusOK, status, "company A reads its own %s", c.Name)
	status, code := get(b.AccessToken)
	assert.Equal(t, http.StatusNotFound, status, "company B reading company A's %s", c.Name)
	assert.Equal(t, string(apperr.CodeNotFound), code)
	status, _ = get("")
	assert.Equal(t, http.StatusUnauthorized, status, "%s without a token", c.Name)
}
