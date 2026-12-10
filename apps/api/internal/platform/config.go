// Package platform holds the shared runtime pieces every module uses:
// configuration, the database pool, the job queue, the mailer and logging.
package platform

import (
	"errors"
	"fmt"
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
}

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
	return fmt.Sprintf("env=%s http=%s db=%s smtp=%s:%d smtp_user=%s smtp_password=%s workers=%d",
		c.Env, c.HTTPAddr, RedactURL(c.DatabaseURL), c.SMTPHost, c.SMTPPort,
		c.SMTPUsername, redact(c.SMTPPassword), c.WorkerConcurrency)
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
