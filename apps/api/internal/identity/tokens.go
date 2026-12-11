package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/assessment-platform/api/internal/platform"
)

const (
	tokenIssuer   = "assessment-platform"
	tokenAudience = "api"
	roleRecruiter = "recruiter"
)

// accessClaims are the claims of an access token. sub is the user ID; cid
// is the company every request with this token is scoped to.
type accessClaims struct {
	CompanyID string `json:"cid"`
	Role      string `json:"role"`
	jwt.RegisteredClaims
}

// tokenSigner signs and verifies HS256 access tokens with the keys from
// JWT_KEYS: the first key signs, every listed key verifies.
type tokenSigner struct {
	keys   []platform.JWTKey
	ttl    time.Duration
	now    func() time.Time
	parser *jwt.Parser
}

func newTokenSigner(keys []platform.JWTKey, ttl time.Duration, now func() time.Time) (*tokenSigner, error) {
	if len(keys) == 0 {
		return nil, errors.New("identity: no JWT signing keys configured")
	}
	return &tokenSigner{
		keys: keys,
		ttl:  ttl,
		now:  now,
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
			jwt.WithIssuer(tokenIssuer),
			jwt.WithAudience(tokenAudience),
			jwt.WithExpirationRequired(),
			jwt.WithIssuedAt(),
			jwt.WithLeeway(5*time.Second),
			jwt.WithTimeFunc(now),
		),
	}, nil
}

// Sign returns an access token for p and when it expires.
func (s *tokenSigner) Sign(p Principal) (string, time.Time, error) {
	now := s.now()
	exp := now.Add(s.ttl)
	claims := accessClaims{
		CompanyID: p.CompanyID.String(),
		Role:      roleRecruiter,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			Subject:   p.UserID.String(),
			Audience:  jwt.ClaimStrings{tokenAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
			ID:        uuid.NewString(),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tok.Header["kid"] = s.keys[0].ID
	signed, err := tok.SignedString(s.keys[0].Secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign access token: %w", err)
	}
	return signed, exp, nil
}

// Verify checks the signature, algorithm, issuer, audience and expiry of
// raw and returns its principal.
func (s *tokenSigner) Verify(raw string) (Principal, error) {
	var claims accessClaims
	_, err := s.parser.ParseWithClaims(raw, &claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		for _, k := range s.keys {
			if k.ID == kid {
				return k.Secret, nil
			}
		}
		return nil, fmt.Errorf("unknown key id %q", kid)
	})
	if err != nil {
		return Principal{}, err
	}
	if claims.Role != roleRecruiter {
		return Principal{}, fmt.Errorf("unexpected role %q", claims.Role)
	}
	uid, err := uuid.Parse(claims.Subject)
	if err != nil {
		return Principal{}, fmt.Errorf("bad subject: %w", err)
	}
	cid, err := uuid.Parse(claims.CompanyID)
	if err != nil {
		return Principal{}, fmt.Errorf("bad company: %w", err)
	}
	return Principal{UserID: UserID(uid), CompanyID: CompanyID(cid)}, nil
}

// newRefreshToken returns a random 256-bit token for the cookie and the
// SHA-256 hash that is stored in its place.
func newRefreshToken() (token string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, fmt.Errorf("generate refresh token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, hashRefreshToken(token), nil
}

func hashRefreshToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
