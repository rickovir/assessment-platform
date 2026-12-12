// Package server assembles the Gin engine: shared middleware, the health
// check and each module's routes.
package server

import (
	"github.com/gin-gonic/gin"

	"github.com/assessment-platform/api/internal/grading"
	"github.com/assessment-platform/api/internal/health"
	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/integrity"
	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/middleware"
	"github.com/assessment-platform/api/internal/platform"
	"github.com/assessment-platform/api/internal/results"
	"github.com/assessment-platform/api/internal/runner"
	"github.com/assessment-platform/api/internal/tests"
)

// Deps are the shared services modules receive when they register routes.
type Deps struct {
	Config platform.Config
	DB     *platform.DB
	Jobs   *platform.Jobs
	Mailer platform.Mailer
}

// New returns the HTTP handler for `app serve`.
func New(d Deps) (*gin.Engine, error) {
	if !d.Config.IsDev() {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.HandleMethodNotAllowed = true
	r.ContextWithFallback = true // c.Done()/c.Value() follow the request context
	if err := r.SetTrustedProxies(d.Config.TrustedProxies); err != nil {
		return nil, err
	}

	r.Use(
		middleware.RequestID(),
		middleware.AccessLog(),
		middleware.Recover(),
		middleware.Errors(),
		middleware.BodyLimit(d.Config.MaxBodyBytes),
	)
	r.NoRoute(middleware.NotFound)
	r.NoMethod(middleware.MethodNotAllowed)

	r.GET("/healthz", health.NewHandler(d.DB).Get)

	v1 := r.Group("/api/v1")
	if err := registerModules(v1, d); err != nil {
		return nil, err
	}
	return r, nil
}

// registerModules is where M1 to M8 mount their routes. Each module owns its
// own paths in packages/api-contract/openapi.yaml. Recruiter routes of M3 to
// M8 go behind identity.RequireRecruiter(idSvc), which scopes the request to
// the recruiter's company (read it with identity.CompanyFromContext).
func registerModules(v1 *gin.RouterGroup, d Deps) error {
	idSvc, err := identity.NewService(identity.NewRepository(d.DB), d.Config)
	if err != nil {
		return err
	}
	identity.Register(v1, identity.NewHandler(idSvc, d.Config.CookieSecure))
	recruiter := identity.RequireRecruiter(idSvc)

	var jobs library.Enqueuer // stays a nil interface when Deps.Jobs is nil (tests)
	if d.Jobs != nil {
		jobs = d.Jobs
	}
	libSvc := library.NewService(library.NewRepository(d.DB), jobs)
	library.Register(v1, library.NewHandler(libSvc), recruiter)

	var testJobs tests.Enqueuer // nil interface when Deps.Jobs is nil (tests)
	if d.Jobs != nil {
		testJobs = d.Jobs
	}
	testSvc := tests.NewService(tests.NewRepository(d.DB), libSvc, testJobs, TestOptions(d.Config))
	tests.Register(v1, tests.NewHandler(testSvc), recruiter)

	var gradeJobs grading.Enqueuer // nil interface when Deps.Jobs is nil (tests)
	if d.Jobs != nil {
		gradeJobs = d.Jobs
	}
	gradeSvc := grading.NewService(grading.NewRepository(d.DB), libSvc, gradeJobs)
	grading.Register(v1, grading.NewHandler(gradeSvc), recruiter)

	var runJobs runner.Enqueuer // nil interface when Deps.Jobs is nil (tests)
	if d.Jobs != nil {
		runJobs = d.Jobs
	}
	runSvc := NewRunner(d.Config, d.DB, libSvc, testSvc, gradeSvc, runJobs)
	runHandler := runner.NewHandler(runSvc, d.Config.CookieSecure)
	runner.Register(v1, runHandler)

	// M8 records events behind M5's candidate cookie and gives M7 the timeline.
	intSvc := integrity.NewService(integrity.NewRepository(d.DB), runSvc)
	integrity.Register(v1, integrity.NewHandler(intSvc), runHandler.RequireCandidate)

	resSvc := results.NewService(results.NewRepository(d.DB), runSvc, testSvc, libSvc, gradeSvc, Timeline(intSvc))
	results.Register(v1, results.NewHandler(resSvc), recruiter)
	return nil
}

// NewRunner builds M5's service and connects it to M6 as the ScoreRecorder,
// so graded and re-graded submits reach the attempt totals. The worker
// calls it too, with jobs nil.
func NewRunner(cfg platform.Config, db *platform.DB, lib *library.Service, t *tests.Service, grades *grading.Service, jobs runner.Enqueuer) *runner.Service {
	svc := runner.NewService(runner.NewRepository(db), lib, t, grades, jobs, runner.Options{InvitationKey: cfg.InvitationKey})
	grades.SetScoreRecorder(svc)
	return svc
}

// TestOptions are M4's settings from the config; the worker uses them too.
func TestOptions(cfg platform.Config) tests.Options {
	return tests.Options{WebBaseURL: cfg.WebBaseURL, InvitationKey: cfg.InvitationKey}
}
