package runner

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/assessment-platform/api/internal/identity"
)

// SessionCookie is the attempt-session cookie. It is httpOnly and limited to
// the candidate paths (/api/v1/c).
const SessionCookie = "ap_attempt"

// SessionCookiePath is where the browser sends the cookie.
const SessionCookiePath = "/api/v1/c"

// sessionLife is how long a session outlives the test's deadline, so a
// candidate who finished can still see the thank-you state.
const sessionLife = 24 * time.Hour

// Claims is what a session cookie proves: the attempt and its company.
type Claims struct {
	AttemptID AttemptID
	CompanyID identity.CompanyID
	ExpiresAt time.Time
}

var errBadSession = errors.New("runner: invalid attempt session")

// sessionKeys signs and checks session cookies. The key is derived from
// INVITATION_KEY with a fixed label, so it is never the key that signs
// invitation tokens and needs no new configuration.
type sessionKeys struct {
	key []byte
}

func newSessionKeys(invitationKey []byte) sessionKeys {
	m := hmac.New(sha256.New, invitationKey)
	m.Write([]byte("m5-attempt-session"))
	return sessionKeys{key: m.Sum(nil)}
}

// payload: 16-byte attempt ID, 16-byte company ID, 8-byte Unix expiry.
const payloadLen = 16 + 16 + 8

func (k sessionKeys) sign(c Claims) string {
	p := make([]byte, payloadLen)
	copy(p[0:16], c.AttemptID[:])
	copy(p[16:32], c.CompanyID[:])
	binary.BigEndian.PutUint64(p[32:40], uint64(c.ExpiresAt.Unix())) //nolint:gosec // a Unix time after 1970
	return base64.RawURLEncoding.EncodeToString(p) + "." + base64.RawURLEncoding.EncodeToString(k.mac(p))
}

func (k sessionKeys) verify(value string, now time.Time) (Claims, error) {
	body, sig, ok := strings.Cut(value, ".")
	if !ok {
		return Claims{}, errBadSession
	}
	p, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil || len(p) != payloadLen {
		return Claims{}, errBadSession
	}
	mac, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(mac, k.mac(p)) {
		return Claims{}, errBadSession
	}
	c := Claims{
		AttemptID: AttemptID(uuid.UUID(p[0:16])),
		CompanyID: identity.CompanyID(uuid.UUID(p[16:32])),
		ExpiresAt: time.Unix(int64(binary.BigEndian.Uint64(p[32:40])), 0).UTC(), //nolint:gosec // signed by us
	}
	if !now.Before(c.ExpiresAt) {
		return Claims{}, errBadSession
	}
	return c, nil
}

func (k sessionKeys) mac(p []byte) []byte {
	m := hmac.New(sha256.New, k.key)
	m.Write(p)
	return m.Sum(nil)
}
