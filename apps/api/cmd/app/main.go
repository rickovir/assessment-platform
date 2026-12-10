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

	"github.com/assessment-platform/api/internal/platform"
	"github.com/assessment-platform/api/internal/server"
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

	workers := platform.NewWorkers()
	// Modules register their workers here, for example:
	//   grading.RegisterWorkers(workers, grading.WorkerDeps{...})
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
