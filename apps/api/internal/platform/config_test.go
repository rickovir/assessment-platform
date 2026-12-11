package platform

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfigDefaults(t *testing.T) {
	t.Setenv("APP_ENV", "dev")
	t.Setenv("DATABASE_URL", "")
	c, err := LoadConfig()
	require.NoError(t, err)
	assert.Equal(t, devDatabaseURL, c.DatabaseURL)
	assert.Equal(t, int64(1<<20), c.MaxBodyBytes)
	assert.Equal(t, 3, c.JobMaxAttempts)
}

func TestLoadConfigRequiresDatabaseURLOutsideDev(t *testing.T) {
	t.Setenv("APP_ENV", "prod")
	t.Setenv("DATABASE_URL", "")
	_, err := LoadConfig()
	assert.ErrorContains(t, err, "DATABASE_URL is required")
}

func TestLoadConfigRejectsBadValues(t *testing.T) {
	t.Setenv("APP_ENV", "dev")
	t.Setenv("DB_MAX_CONNS", "lots")
	_, err := LoadConfig()
	assert.ErrorContains(t, err, "DB_MAX_CONNS must be an integer")
}

func TestConfigStringRedactsSecrets(t *testing.T) {
	c := Config{DatabaseURL: "postgres://app:hunter2@db:5432/app", SMTPPassword: "s3cret", Judge0APIKey: "j0-key"}
	s := c.String()
	assert.NotContains(t, s, "j0-key")
	assert.NotContains(t, s, "hunter2")
	assert.NotContains(t, s, "s3cret")
	assert.Contains(t, s, "postgres://app:***@db:5432/app")
}

func TestLoadConfigJWTKeys(t *testing.T) {
	t.Setenv("APP_ENV", "prod")
	t.Setenv("DATABASE_URL", "postgres://x@db/app")
	t.Setenv("INVITATION_KEY", strings.Repeat("i", 32))

	t.Setenv("JWT_KEYS", "")
	_, err := LoadConfig()
	assert.ErrorContains(t, err, "JWT_KEYS is required")

	t.Setenv("JWT_KEYS", "k1:short")
	_, err = LoadConfig()
	assert.ErrorContains(t, err, "at least 32 bytes")

	t.Setenv("JWT_KEYS", "k2:"+strings.Repeat("b", 32)+", k1:"+strings.Repeat("a", 40))
	c, err := LoadConfig()
	require.NoError(t, err)
	require.Len(t, c.JWTKeys, 2)
	assert.Equal(t, "k2", c.JWTKeys[0].ID, "the first key signs")
	assert.True(t, c.CookieSecure, "cookies are Secure outside dev and test")
	assert.Equal(t, 15*time.Minute, c.AccessTokenTTL)
	assert.NotContains(t, c.String(), strings.Repeat("a", 40))
}

func TestLoadConfigInvitationSettings(t *testing.T) {
	t.Setenv("APP_ENV", "dev")
	c, err := LoadConfig()
	require.NoError(t, err)
	assert.Equal(t, "http://localhost:3000", c.WebBaseURL)
	assert.Equal(t, devInvitationKey, string(c.InvitationKey))

	t.Setenv("WEB_BASE_URL", "https://assess.example.com/")
	c, err = LoadConfig()
	require.NoError(t, err)
	assert.Equal(t, "https://assess.example.com", c.WebBaseURL, "trailing slash dropped")

	t.Setenv("WEB_BASE_URL", "assess.example.com")
	_, err = LoadConfig()
	assert.ErrorContains(t, err, "WEB_BASE_URL must be an http or https URL")

	t.Setenv("WEB_BASE_URL", "")
	t.Setenv("APP_ENV", "prod")
	t.Setenv("DATABASE_URL", "postgres://x@db/app")
	t.Setenv("JWT_KEYS", "k1:"+strings.Repeat("a", 32))
	t.Setenv("INVITATION_KEY", "")
	_, err = LoadConfig()
	assert.ErrorContains(t, err, "INVITATION_KEY is required")
	t.Setenv("INVITATION_KEY", "short")
	_, err = LoadConfig()
	assert.ErrorContains(t, err, "INVITATION_KEY must be at least 32 bytes")
}
