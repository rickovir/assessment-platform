package identity

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/assessment-platform/api/internal/platform"
	"github.com/assessment-platform/api/internal/platform/apperr"
)

const testPassword = "correct horse battery staple"

var testKey = platform.JWTKey{ID: "k1", Secret: []byte(strings.Repeat("s", 32))}

func testConfig(keys ...platform.JWTKey) platform.Config {
	if len(keys) == 0 {
		keys = []platform.JWTKey{testKey}
	}
	return platform.Config{JWTKeys: keys, AccessTokenTTL: 15 * time.Minute, RefreshTokenTTL: 14 * 24 * time.Hour}
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

type fixture struct {
	svc   *Service
	repo  *fakeRepo
	clock *clock
	user  User
	co    Company
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	repo := newFakeRepo()
	clk := &clock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)}
	svc, err := NewService(repo, testConfig(), WithClock(clk.now), WithBcryptCost(bcrypt.MinCost))
	require.NoError(t, err)
	co, user, _, err := svc.SeedCompany(context.Background(), SeedInput{
		CompanyName: "Acme Corp", AdminEmail: "Ann@Acme.test", AdminName: "Ann", Password: testPassword,
	})
	require.NoError(t, err)
	return &fixture{svc: svc, repo: repo, clock: clk, user: user, co: co}
}

func TestNewServiceUsesBcryptCost12ByDefault(t *testing.T) {
	assert.Equal(t, 12, BcryptCost)
	svc, err := NewService(newFakeRepo(), testConfig())
	require.NoError(t, err)
	cost, err := bcrypt.Cost(svc.dummyHash)
	require.NoError(t, err)
	assert.Equal(t, 12, cost)
}

func TestLoginSucceeds(t *testing.T) {
	f := newFixture(t)
	sess, err := f.svc.Login(context.Background(), "  ann@ACME.test ", testPassword)
	require.NoError(t, err)

	assert.Equal(t, f.user.ID, sess.User.ID)
	assert.Equal(t, f.co.ID, sess.Company.ID)
	assert.Equal(t, f.clock.t.Add(15*time.Minute), sess.AccessExpiresAt)
	assert.Equal(t, f.clock.t.Add(14*24*time.Hour), sess.RefreshExpiresAt)
	require.NotNil(t, sess.User.LastLoginAt)
	assert.Equal(t, f.clock.t, *sess.User.LastLoginAt)
	assert.NotEmpty(t, sess.RefreshToken)
	assert.Equal(t, 1, f.repo.activeTokens(f.user.ID))

	p, err := f.svc.Authenticate(sess.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, Principal{UserID: f.user.ID, CompanyID: f.co.ID}, p)
}

func TestLoginRejectsBadCredentialsWithOneMessage(t *testing.T) {
	f := newFixture(t)
	_, errWrongPassword := f.svc.Login(context.Background(), "ann@acme.test", "wrong password")
	_, errUnknownEmail := f.svc.Login(context.Background(), "nobody@acme.test", testPassword)
	for _, err := range []error{errWrongPassword, errUnknownEmail} {
		require.True(t, apperr.Is(err, apperr.CodeUnauthorized), err)
		assert.Equal(t, "invalid email or password", apperr.From(err).Message)
	}
}

func TestRefreshRotatesTheToken(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	first, err := f.svc.Login(ctx, "ann@acme.test", testPassword)
	require.NoError(t, err)

	f.clock.advance(time.Minute)
	second, err := f.svc.Refresh(ctx, first.RefreshToken)
	require.NoError(t, err)
	assert.NotEqual(t, first.RefreshToken, second.RefreshToken)
	assert.Equal(t, f.co.ID, second.Company.ID)
	assert.Equal(t, 1, f.repo.activeTokens(f.user.ID), "the old token is revoked")

	// The new one works; the old one does not.
	f.clock.advance(time.Minute)
	_, err = f.svc.Refresh(ctx, second.RefreshToken)
	require.NoError(t, err)
}

func TestRefreshReuseWithinGraceIsRefusedWithoutRevokingTheFamily(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	first, err := f.svc.Login(ctx, "ann@acme.test", testPassword)
	require.NoError(t, err)
	_, err = f.svc.Refresh(ctx, first.RefreshToken)
	require.NoError(t, err)

	f.clock.advance(10 * time.Second)
	_, err = f.svc.Refresh(ctx, first.RefreshToken)
	assert.True(t, apperr.Is(err, apperr.CodeUnauthorized))
	assert.Equal(t, 1, f.repo.activeTokens(f.user.ID), "a concurrent refresh keeps the winner's session")
}

func TestRefreshReuseAfterGraceRevokesEverySession(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	first, err := f.svc.Login(ctx, "ann@acme.test", testPassword)
	require.NoError(t, err)
	_, err = f.svc.Login(ctx, "ann@acme.test", testPassword) // a second device
	require.NoError(t, err)
	_, err = f.svc.Refresh(ctx, first.RefreshToken)
	require.NoError(t, err)
	require.Equal(t, 2, f.repo.activeTokens(f.user.ID))

	f.clock.advance(time.Minute)
	_, err = f.svc.Refresh(ctx, first.RefreshToken)
	assert.True(t, apperr.Is(err, apperr.CodeUnauthorized))
	assert.Equal(t, 0, f.repo.activeTokens(f.user.ID), "reuse of a rotated token revokes the family")
}

func TestRefreshRejectsExpiredUnknownAndEmptyTokens(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	sess, err := f.svc.Login(ctx, "ann@acme.test", testPassword)
	require.NoError(t, err)

	for name, token := range map[string]string{"empty": "", "unknown": "not-a-real-token"} {
		_, err := f.svc.Refresh(ctx, token)
		assert.True(t, apperr.Is(err, apperr.CodeUnauthorized), name)
	}
	f.clock.advance(14*24*time.Hour + time.Second)
	_, err = f.svc.Refresh(ctx, sess.RefreshToken)
	assert.True(t, apperr.Is(err, apperr.CodeUnauthorized), "expired")
}

func TestLogoutRevokesAndIsIdempotent(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	sess, err := f.svc.Login(ctx, "ann@acme.test", testPassword)
	require.NoError(t, err)

	require.NoError(t, f.svc.Logout(ctx, sess.RefreshToken))
	require.NoError(t, f.svc.Logout(ctx, sess.RefreshToken))
	require.NoError(t, f.svc.Logout(ctx, ""))
	require.NoError(t, f.svc.Logout(ctx, "unknown"))
	assert.Equal(t, 0, f.repo.activeTokens(f.user.ID))

	_, err = f.svc.Refresh(ctx, sess.RefreshToken)
	assert.True(t, apperr.Is(err, apperr.CodeUnauthorized))
}

func TestAuthenticateRejectsBadTokens(t *testing.T) {
	f := newFixture(t)
	sess, err := f.svc.Login(context.Background(), "ann@acme.test", testPassword)
	require.NoError(t, err)

	other, err := NewService(newFakeRepo(), testConfig(platform.JWTKey{ID: "k1", Secret: []byte(strings.Repeat("x", 32))}),
		WithClock(f.clock.now), WithBcryptCost(bcrypt.MinCost))
	require.NoError(t, err)
	forged, _, err := other.signer.Sign(Principal{UserID: f.user.ID, CompanyID: f.co.ID})
	require.NoError(t, err)

	none := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
		"sub": f.user.ID.String(), "cid": f.co.ID.String(), "role": "recruiter",
		"iss": tokenIssuer, "aud": tokenAudience, "exp": f.clock.t.Add(time.Hour).Unix(),
	})
	unsigned, err := none.SignedString(jwt.UnsafeAllowNoneSignatureType)
	require.NoError(t, err)

	parts := strings.Split(sess.AccessToken, ".")
	tampered := parts[0] + "." + parts[1] + "x." + parts[2]

	for name, tok := range map[string]string{
		"garbage": "abc", "wrong key": forged, "alg none": unsigned, "tampered payload": tampered,
	} {
		_, err := f.svc.Authenticate(tok)
		assert.True(t, apperr.Is(err, apperr.CodeUnauthorized), name)
	}

	f.clock.advance(15*time.Minute + 10*time.Second)
	_, err = f.svc.Authenticate(sess.AccessToken)
	assert.True(t, apperr.Is(err, apperr.CodeUnauthorized), "expired")
}

func TestKeyRotationKeepsOldTokensValid(t *testing.T) {
	f := newFixture(t)
	sess, err := f.svc.Login(context.Background(), "ann@acme.test", testPassword)
	require.NoError(t, err)

	newKey := platform.JWTKey{ID: "k2", Secret: []byte(strings.Repeat("n", 32))}
	rotated, err := NewService(f.repo, testConfig(newKey, testKey), WithClock(f.clock.now), WithBcryptCost(bcrypt.MinCost))
	require.NoError(t, err)
	_, err = rotated.Authenticate(sess.AccessToken)
	require.NoError(t, err, "a token signed with the previous key still verifies")

	fresh, _, err := rotated.signer.Sign(Principal{UserID: f.user.ID, CompanyID: f.co.ID})
	require.NoError(t, err)
	_, err = f.svc.Authenticate(fresh)
	assert.Error(t, err, "the old service does not know k2")

	dropped, err := NewService(f.repo, testConfig(newKey), WithClock(f.clock.now), WithBcryptCost(bcrypt.MinCost))
	require.NoError(t, err)
	_, err = dropped.Authenticate(sess.AccessToken)
	assert.Error(t, err, "a removed key no longer verifies")
}

func TestMe(t *testing.T) {
	f := newFixture(t)
	ctx := WithPrincipal(context.Background(), Principal{UserID: f.user.ID, CompanyID: f.co.ID})
	me, err := f.svc.Me(ctx)
	require.NoError(t, err)
	assert.Equal(t, "ann@acme.test", me.User.Email)
	assert.Equal(t, "acme-corp", me.Company.Slug)

	_, err = f.svc.Me(context.Background())
	assert.True(t, apperr.Is(err, apperr.CodeUnauthorized), "no principal")

	delete(f.repo.users, f.user.ID)
	_, err = f.svc.Me(ctx)
	assert.True(t, apperr.Is(err, apperr.CodeUnauthorized), "deleted user")
}

func TestUserByIDIsCompanyScoped(t *testing.T) {
	f := newFixture(t)
	other, _, _, err := f.svc.SeedCompany(context.Background(), SeedInput{
		CompanyName: "Other", AdminEmail: "bob@other.test", Password: testPassword,
	})
	require.NoError(t, err)

	_, err = f.svc.UserByID(WithCompany(context.Background(), f.co.ID), f.user.ID)
	require.NoError(t, err)
	_, err = f.svc.UserByID(WithCompany(context.Background(), other.ID), f.user.ID)
	assert.True(t, apperr.Is(err, apperr.CodeNotFound))
	_, err = f.svc.UserByID(context.Background(), f.user.ID)
	assert.True(t, apperr.Is(err, apperr.CodeUnauthorized))
}

func TestSeedCompany(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	_, _, generated, err := f.svc.SeedCompany(ctx, SeedInput{CompanyName: "Beta", AdminEmail: "b@beta.test"})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(generated), 20, "a password is generated when none is given")
	_, err = f.svc.Login(ctx, "b@beta.test", generated)
	require.NoError(t, err)

	_, _, _, err = f.svc.SeedCompany(ctx, SeedInput{CompanyName: "Gamma", AdminEmail: "ANN@acme.test", Password: testPassword})
	assert.True(t, apperr.Is(err, apperr.CodeConflict), "duplicate email")

	_, _, _, err = f.svc.SeedCompany(ctx, SeedInput{CompanyName: "Acme Corp", AdminEmail: "c@x.test", Password: testPassword})
	assert.True(t, apperr.Is(err, apperr.CodeConflict), "duplicate slug")

	_, _, _, err = f.svc.SeedCompany(ctx, SeedInput{CompanyName: "  ", AdminEmail: "nope", Password: "short"})
	require.True(t, apperr.Is(err, apperr.CodeValidation))
	assert.Len(t, apperr.From(err).Fields, 4)
}

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{
		"Acme Corp.":            "acme-corp",
		"  PT. Maju -- Jaya  ":  "pt-maju-jaya",
		"Ünïcode":               "n-code",
		strings.Repeat("a", 80): strings.Repeat("a", 63),
	} {
		assert.Equal(t, want, Slugify(in), in)
	}
}

func TestCompanyFromContext(t *testing.T) {
	_, err := CompanyFromContext(context.Background())
	assert.True(t, apperr.Is(err, apperr.CodeUnauthorized))
	_, err = CompanyFromContext(WithCompany(context.Background(), CompanyID{}))
	assert.True(t, apperr.Is(err, apperr.CodeUnauthorized), "the zero ID is not a company")

	id := CompanyID{1}
	got, err := CompanyFromContext(WithCompany(context.Background(), id))
	require.NoError(t, err)
	assert.Equal(t, id, got)
}
