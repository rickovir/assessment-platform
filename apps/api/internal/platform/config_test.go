package platform

import (
	"testing"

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
	c := Config{DatabaseURL: "postgres://app:hunter2@db:5432/app", SMTPPassword: "s3cret"}
	s := c.String()
	assert.NotContains(t, s, "hunter2")
	assert.NotContains(t, s, "s3cret")
	assert.Contains(t, s, "postgres://app:***@db:5432/app")
}
