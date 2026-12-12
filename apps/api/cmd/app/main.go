// Command app is the single backend binary:
//
//	app serve              HTTP API
//	app worker             River background jobs
//	app migrate <command>  database migrations (app migrate help)
//	app seed company ...   create a company and its first recruiter
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/assessment-platform/api/internal/execution"
	"github.com/assessment-platform/api/internal/grading"
	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/platform"
	"github.com/assessment-platform/api/internal/runner"
	"github.com/assessment-platform/api/internal/server"
	"github.com/assessment-platform/api/internal/tests"
)

const usage = `usage: app <serve|worker|migrate|seed|healthcheck> [args]
  serve        run the HTTP API on HTTP_ADDR
  worker       run background jobs
  migrate      up | down [N|all] | version | force VERSION
  seed         company --name NAME --admin-email EMAIL (creates a company and its first recruiter)
  healthcheck  exit 0 if the local API's /healthz returns 200 (for container health checks)`

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("exiting", "err", err)
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	cfg, err := platform.LoadConfig()
	if err != nil {
		return fmt.Errorf("invalid configuration:\n%w", err)
	}
	logger := platform.NewLogger(os.Stdout, cfg.LogLevel, cfg.LogJSON)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch args[0] {
	case "serve":
		logger.Info("starting api", "config", cfg.String())
		return serve(ctx, cfg, logger)
	case "worker":
		logger.Info("starting worker", "config", cfg.String())
		return worker(ctx, cfg, logger)
	case "migrate":
		return platform.RunMigrate(ctx, cfg, args[1:], os.Stdout)
	case "seed":
		return seed(ctx, cfg, args[1:], os.Stdout)
	case "healthcheck":
		return healthcheck(ctx, cfg)
	case "help", "-h", "--help":
		fmt.Println(usage)
		return nil
	default:
		return fmt.Errorf("unknown mode %q\n%s", args[0], usage)
	}
}

func serve(ctx context.Context, cfg platform.Config, logger *slog.Logger) error {
	db, err := platform.OpenDB(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := platform.CheckJobTables(ctx, db); err != nil {
		return err
	}
	jobs, err := platform.NewJobs(db, cfg, nil, logger)
	if err != nil {
		return err
	}
	mailer, err := platform.NewMailer(cfg)
	if err != nil {
		return err
	}
	handler, err := server.New(server.Deps{Config: cfg, DB: db, Jobs: jobs, Mailer: mailer})
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		logger.Info("api listening", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("listen on %s: %w", cfg.HTTPAddr, err)
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	logger.Info("shutting down api", "timeout", cfg.ShutdownTimeout.String())
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	return nil
}

func worker(ctx context.Context, cfg platform.Config, logger *slog.Logger) error {
	db, err := platform.OpenDB(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := platform.CheckJobTables(ctx, db); err != nil {
		return err
	}

	codeRun, err := codeRunner(cfg, logger)
	if err != nil {
		return err
	}
	mailer, err := platform.NewMailer(cfg)
	if err != nil {
		return err
	}
	workers := platform.NewWorkers()
	// Modules register their workers here.
	libSvc := library.NewService(library.NewRepository(db), nil)
	library.RegisterWorkers(workers, libSvc, codeRun)
	testSvc := tests.NewService(tests.NewRepository(db), libSvc, nil, server.TestOptions(cfg))
	tests.RegisterWorkers(workers, testSvc, mailer)
	// M6 grades code and M5 records the scores; the worker never enqueues,
	// so jobs is nil.
	gradeSvc := grading.NewService(grading.NewRepository(db), libSvc, nil)
	grading.RegisterWorkers(workers, gradeSvc, codeRun)
	runner.RegisterWorkers(workers, server.NewRunner(cfg, db, libSvc, testSvc, gradeSvc, nil))
	jobs, err := platform.NewJobs(db, cfg, workers, logger)
	if err != nil {
		return err
	}
	// Jobs run under their own context so SIGTERM stops fetching first and
	// gives running jobs ShutdownTimeout to finish.
	if err := jobs.Start(context.WithoutCancel(ctx)); err != nil {
		return fmt.Errorf("start worker: %w", err)
	}
	logger.Info("worker running", "concurrency", cfg.WorkerConcurrency)

	<-ctx.Done()
	logger.Info("stopping worker", "timeout", cfg.ShutdownTimeout.String())
	stopCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	return jobs.Stop(stopCtx)
}

// codeRunner is M2's Judge0 runner. Only the worker builds one. Without
// JUDGE0_URL every run fails as an invalid request, so verify and grading
// jobs record an error the recruiter can read instead of retrying.
func codeRunner(cfg platform.Config, logger *slog.Logger) (execution.CodeRunner, error) {
	if cfg.Judge0URL == "" {
		logger.Warn("JUDGE0_URL is not set: code runs will fail")
		return unconfiguredRunner{}, nil
	}
	// JUDGE0_URL=fake accepts every case without running anything, for the
	// end-to-end tests and demos. Refused outside dev and test.
	if cfg.Judge0URL == "fake" {
		if cfg.Env != "dev" && cfg.Env != "test" {
			return nil, fmt.Errorf("JUDGE0_URL=fake is only allowed when APP_ENV is dev or test")
		}
		logger.Warn("JUDGE0_URL=fake: every code run passes without running")
		return &execution.FakeRunner{}, nil
	}
	return execution.NewJudge0(execution.Judge0Config{BaseURL: cfg.Judge0URL, APIKey: cfg.Judge0APIKey})
}

type unconfiguredRunner struct{}

func (unconfiguredRunner) Submit(context.Context, execution.RunRequest) (execution.BatchID, error) {
	return "", fmt.Errorf("%w: code execution is not configured (JUDGE0_URL is not set)", execution.ErrInvalidRequest)
}

func (unconfiguredRunner) Result(context.Context, execution.BatchID) (execution.RunResult, error) {
	return execution.RunResult{}, execution.ErrNotFound
}

// healthcheck lets distroless containers (no curl) probe the API.
func healthcheck(ctx context.Context, cfg platform.Config) error {
	_, port, err := net.SplitHostPort(cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("HTTP_ADDR: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+port+"/healthz", nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz returned %d", res.StatusCode)
	}
	return nil
}
