// Package platform holds the shared runtime pieces every module uses:
// configuration, the database pool, the job queue, the mailer and logging.
package platform

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is read once at start-up from environment variables.
// See .env.example at the repository root for every variable.
type Config struct {
	Env      string // dev, test, staging, prod
	HTTPAddr string
	LogLevel string
	LogJSON  bool

	DatabaseURL     string
	DBMaxConns      int32
	DBConnectWithin time.Duration

	TrustedProxies  []string
	MaxBodyBytes    int64
	ShutdownTimeout time.Duration

	WorkerConcurrency int
	JobMaxAttempts    int

	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	MailFrom     string

	// JWTKeys sign and verify access tokens. The first key signs; every key
	// verifies, so a key is rotated by putting a new one first and removing
	// the old one after AccessTokenTTL.
	JWTKeys         []JWTKey
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	// CookieSecure marks session cookies Secure (HTTPS only).
	CookieSecure bool

	// Judge0URL and Judge0APIKey reach the code execution sandbox (M2).
	// Only the worker reads them; the API never talks to Judge0.
	Judge0URL    string
	Judge0APIKey string

	// WebBaseURL is where candidates open their links (M4): links are
	// WebBaseURL + "/t/" + token.
	WebBaseURL string
	// InvitationKey signs invitation tokens (M4). Changing it changes every
	// link the server rebuilds; links already sent keep working.
	InvitationKey []byte
}

// JWTKey is one HMAC key, named by the token header's kid.
type JWTKey struct {
	ID     string
	Secret []byte
}

// minJWTSecretBytes is the HS256 key length: shorter keys are refused.
const minJWTSecretBytes = 32

// devJWTKeys is used only when APP_ENV is dev or test and JWT_KEYS is unset.
const devJWTKeys = "dev:insecure-development-signing-key-change-me" //nolint:gosec // local dev key

// devInvitationKey is used only when APP_ENV is dev or test and INVITATION_KEY is unset.
const devInvitationKey = "insecure-development-invitation-key-change-me" //nolint:gosec // local dev key

// devDatabaseURL matches infra/docker-compose.yml; never used outside dev and test.
const devDatabaseURL = "postgres://app:app@localhost:5432/app?sslmode=disable" //nolint:gosec // local dev credentials

// LoadConfig reads configuration from the environment. Defaults suit local
// development; outside APP_ENV=dev, DATABASE_URL must be set explicitly.
func LoadConfig() (Config, error) {
	var errs []error
	c := Config{
		Env:             env("APP_ENV", "dev"),
		HTTPAddr:        env("HTTP_ADDR", ":8080"),
		LogLevel:        env("LOG_LEVEL", "info"),
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		TrustedProxies:  splitList(os.Getenv("TRUSTED_PROXIES")),
		SMTPHost:        env("SMTP_HOST", "localhost"),
		SMTPUsername:    os.Getenv("SMTP_USERNAME"),
		SMTPPassword:    os.Getenv("SMTP_PASSWORD"),
		MailFrom:        env("MAIL_FROM", "Assessment Platform <no-reply@localhost>"),
		Judge0URL:       os.Getenv("JUDGE0_URL"),
		Judge0APIKey:    os.Getenv("JUDGE0_API_KEY"),
		WebBaseURL:      strings.TrimRight(env("WEB_BASE_URL", "http://localhost:3000"), "/"),
		DBConnectWithin: 30 * time.Second,
		ShutdownTimeout: 30 * time.Second,
	}
	c.LogJSON = envBool("LOG_JSON", c.Env != "dev", &errs)
	maxConns := envInt("DB_MAX_CONNS", 20, &errs)
	if maxConns < 1 || maxConns > 1000 {
		errs = append(errs, fmt.Errorf("DB_MAX_CONNS must be between 1 and 1000, got %d", maxConns))
		maxConns = 20
	}
	c.DBMaxConns = int32(maxConns) //nolint:gosec // bounded above
	c.MaxBodyBytes = int64(envInt("MAX_BODY_BYTES", 1<<20, &errs))
	c.WorkerConcurrency = envInt("WORKER_CONCURRENCY", 10, &errs)
	c.JobMaxAttempts = envInt("JOB_MAX_ATTEMPTS", 3, &errs)
	c.SMTPPort = envInt("SMTP_PORT", 1025, &errs)
	c.AccessTokenTTL = envDuration("ACCESS_TOKEN_TTL", 15*time.Minute, &errs)
	c.RefreshTokenTTL = envDuration("REFRESH_TOKEN_TTL", 14*24*time.Hour, &errs)
	c.CookieSecure = envBool("COOKIE_SECURE", c.Env != "dev" && c.Env != "test", &errs)
	if c.AccessTokenTTL < time.Minute || c.RefreshTokenTTL <= c.AccessTokenTTL {
		errs = append(errs, errors.New("ACCESS_TOKEN_TTL must be at least 1m and shorter than REFRESH_TOKEN_TTL"))
	}

	rawKeys := os.Getenv("JWT_KEYS")
	if rawKeys == "" && (c.Env == "dev" || c.Env == "test") {
		rawKeys = devJWTKeys
	}
	keys, err := parseJWTKeys(rawKeys)
	if err != nil {
		errs = append(errs, err)
	}
	c.JWTKeys = keys

	invKey := os.Getenv("INVITATION_KEY")
	if invKey == "" && (c.Env == "dev" || c.Env == "test") {
		invKey = devInvitationKey
	}
	switch {
	case invKey == "":
		errs = append(errs, errors.New("INVITATION_KEY is required when APP_ENV is not dev or test (32+ random bytes)"))
	case len(invKey) < minJWTSecretBytes:
		errs = append(errs, fmt.Errorf("INVITATION_KEY must be at least %d bytes", minJWTSecretBytes))
	}
	c.InvitationKey = []byte(invKey)
	if u, err := url.Parse(c.WebBaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		errs = append(errs, fmt.Errorf("WEB_BASE_URL must be an http or https URL, got %q", c.WebBaseURL))
	}

	if c.DatabaseURL == "" {
		if c.Env == "dev" || c.Env == "test" {
			c.DatabaseURL = devDatabaseURL
		} else {
			errs = append(errs, errors.New("DATABASE_URL is required when APP_ENV is not dev or test"))
		}
	}
	switch c.Env {
	case "dev", "test", "staging", "prod":
	default:
		errs = append(errs, fmt.Errorf("APP_ENV must be dev, test, staging or prod, got %q", c.Env))
	}
	if c.WorkerConcurrency < 1 {
		errs = append(errs, errors.New("WORKER_CONCURRENCY must be at least 1"))
	}
	if c.JobMaxAttempts < 1 {
		errs = append(errs, errors.New("JOB_MAX_ATTEMPTS must be at least 1"))
	}
	return c, errors.Join(errs...)
}

// String renders the config for logs with secrets redacted.
func (c Config) String() string {
	kids := make([]string, len(c.JWTKeys))
	for i, k := range c.JWTKeys {
		kids[i] = k.ID
	}
	return fmt.Sprintf("env=%s http=%s db=%s smtp=%s:%d smtp_user=%s smtp_password=%s workers=%d jwt_kids=%s judge0=%s judge0_key=%s web=%s",
		c.Env, c.HTTPAddr, RedactURL(c.DatabaseURL), c.SMTPHost, c.SMTPPort,
		c.SMTPUsername, redact(c.SMTPPassword), c.WorkerConcurrency, strings.Join(kids, ","),
		RedactURL(c.Judge0URL), redact(c.Judge0APIKey), c.WebBaseURL)
}

// IsDev reports whether the app runs in local development.
func (c Config) IsDev() bool { return c.Env == "dev" }

// RedactURL hides the password in a URL like postgres://user:pass@host/db.
func RedactURL(raw string) string {
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok {
		return redact(raw)
	}
	creds, host, ok := strings.Cut(rest, "@")
	if !ok {
		return raw
	}
	user, _, _ := strings.Cut(creds, ":")
	return scheme + "://" + user + ":***@" + host
}

func redact(s string) string {
	if s == "" {
		return ""
	}
	return "***"
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func envInt(key string, def int, errs *[]error) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s must be an integer, got %q", key, v))
		return def
	}
	return n
}

func envBool(key string, def bool, errs *[]error) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s must be true or false, got %q", key, v))
		return def
	}
	return b
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseJWTKeys reads JWT_KEYS: comma-separated kid:secret pairs, signing key
// first. Each secret needs at least 32 bytes.
func parseJWTKeys(raw string) ([]JWTKey, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, errors.New("JWT_KEYS is required when APP_ENV is not dev or test (kid:secret, comma-separated)")
	}
	var keys []JWTKey
	seen := map[string]bool{}
	for _, pair := range splitList(raw) {
		id, secret, ok := strings.Cut(pair, ":")
		id = strings.TrimSpace(id)
		switch {
		case !ok || id == "":
			return nil, errors.New("JWT_KEYS entries must look like kid:secret")
		case len(secret) < minJWTSecretBytes:
			return nil, fmt.Errorf("JWT_KEYS secret for kid %q must be at least %d bytes", id, minJWTSecretBytes)
		case seen[id]:
			return nil, fmt.Errorf("JWT_KEYS has kid %q twice", id)
		}
		seen[id] = true
		keys = append(keys, JWTKey{ID: id, Secret: []byte(secret)})
	}
	return keys, nil
}

func envDuration(key string, def time.Duration, errs *[]error) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s must be a duration like 15m, got %q", key, v))
		return def
	}
	return d
}
