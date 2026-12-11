package runner

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"log/slog"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/assessment-platform/api/internal/grading"
	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/platform/apperr"
	"github.com/assessment-platform/api/internal/tests"
)

// Library is what M5 reads from M3 (*library.Service implements it).
type Library interface {
	library.QuestionReader
	GetModule(ctx context.Context, id library.ModuleID) (library.Module, error)
	Languages(ctx context.Context) ([]library.Language, error)
}

// Tests is what M5 uses of M4 (*tests.Service implements it).
type Tests interface {
	tests.InvitationResolver
	tests.InvitationProgress
	tests.TestReader
}

// Enqueuer inserts a River job in a transaction (platform.Jobs).
type Enqueuer interface {
	InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Options configure the service.
type Options struct {
	// InvitationKey is M4's key; the session cookie key is derived from it.
	InvitationKey []byte
}

// Service holds M5's rules. It implements AttemptReader for M7 and
// grading.ScoreRecorder for M6.
type Service struct {
	repo    *Repository
	lib     Library
	tests   Tests
	subs    grading.Submissions
	graders *grading.Registry
	jobs    Enqueuer // nil: no finalize jobs are scheduled (the worker, tests)
	keys    sessionKeys
	now     func() time.Time
	modules moduleCache
}

var (
	_ AttemptReader         = (*Service)(nil)
	_ grading.ScoreRecorder = (*Service)(nil)
)

// NewService builds the service. subs is M6's *grading.Service.
func NewService(repo *Repository, lib Library, t Tests, subs grading.Submissions, jobs Enqueuer, opts Options) *Service {
	return &Service{
		repo: repo, lib: lib, tests: t, subs: subs, graders: grading.DefaultRegistry(subs), jobs: jobs,
		keys: newSessionKeys(opts.InvitationKey), now: time.Now,
		modules: moduleCache{entries: map[moduleKey]moduleEntry{}},
	}
}

// SetClock replaces the clock, for tests of deadlines.
func (s *Service) SetClock(now func() time.Time) { s.now = now }

var (
	errFinished     = apperr.New(apperr.CodeConflict, "you have finished this test")
	errTimeUp       = apperr.New(apperr.CodeConflict, "time is up for this module")
	errSubmitted    = apperr.New(apperr.CodeConflict, "this module has been submitted")
	errNotStarted   = apperr.New(apperr.CodeConflict, "start this module first")
	errOtherOpen    = apperr.New(apperr.CodeConflict, "submit the module you have open first")
	errOutOfOrder   = apperr.New(apperr.CodeConflict, "this test's modules are taken in order")
	errTestClosed   = apperr.New(apperr.CodeForbidden, "this test is closed")
	errNoModule     = apperr.New(apperr.CodeNotFound, "module not found")
	errNoQuestion   = apperr.New(apperr.CodeNotFound, "question not found")
	errNoSubmission = apperr.New(apperr.CodeNotFound, "submission not found")
)

// ---------- opening the link ----------

// Open resolves a candidate's link, creates their attempt on the first
// visit (and marks the invitation started), settles any expired module and
// returns the session with the cookie value that proves it.
func (s *Service) Open(ctx context.Context, token string) (Session, string, time.Time, error) {
	inv, err := s.tests.ByToken(ctx, token)
	if err != nil {
		return Session{}, "", time.Time{}, err
	}
	ctx = identity.WithCompany(ctx, inv.CompanyID)
	cfg, err := s.tests.Test(ctx, inv.TestID)
	if err != nil {
		return Session{}, "", time.Time{}, err
	}
	var a attemptRow
	err = s.repo.InTx(ctx, func(r *Repository) error {
		var created bool
		var err error
		a, created, err = r.EnsureAttempt(ctx, inv)
		if err != nil || !created {
			return err
		}
		// Finish the attempt when the test closes, whatever the candidate does.
		return s.scheduleFinalize(ctx, r, a.ID, cfg.DeadlineAt.Add(Grace+time.Second))
	})
	if err != nil {
		return Session{}, "", time.Time{}, err
	}
	if inv.Status == tests.InvitationPending || inv.Status == tests.InvitationSent {
		if err := s.tests.MarkStarted(ctx, inv.ID); err != nil {
			return Session{}, "", time.Time{}, err
		}
	}
	state, err := s.State(ctx, a.ID)
	if err != nil {
		return Session{}, "", time.Time{}, err
	}
	expires := cfg.DeadlineAt.Add(sessionLife)
	cookie := s.keys.sign(Claims{AttemptID: a.ID, CompanyID: inv.CompanyID, ExpiresAt: expires})
	return Session{
		Test:       SessionTest{Name: cfg.Name, Intro: cfg.Intro, DeadlineAt: cfg.DeadlineAt, Sequential: cfg.Sequential},
		Candidate:  SessionCandidate{Name: inv.CandidateName, Email: inv.CandidateEmail},
		Attempt:    state,
		ServerTime: state.ServerTime,
	}, cookie, expires, nil
}

// Authenticate checks a session cookie and returns the context scoped to
// its company, with the attempt ID.
func (s *Service) Authenticate(ctx context.Context, cookie string) (context.Context, AttemptID, error) {
	c, err := s.keys.verify(cookie, s.now())
	if err != nil {
		return ctx, AttemptID{}, apperr.Wrap(err, apperr.CodeUnauthorized, "open your test link again")
	}
	return identity.WithCompany(ctx, c.CompanyID), c.AttemptID, nil
}

// ---------- reading state ----------

// State returns the attempt and its modules, after settling expired ones.
func (s *Service) State(ctx context.Context, id AttemptID) (AttemptState, error) {
	if err := s.settle(ctx, id); err != nil {
		return AttemptState{}, err
	}
	a, err := s.repo.GetAttempt(ctx, id, false)
	if err != nil {
		return AttemptState{}, err
	}
	cfg, err := s.tests.Test(ctx, a.TestID)
	if err != nil {
		return AttemptState{}, err
	}
	mods, err := s.repo.ListModules(ctx, id)
	if err != nil {
		return AttemptState{}, err
	}
	now := s.now()
	out := AttemptState{
		ID: a.ID, Status: a.Status, StartedAt: a.StartedAt, FinishedAt: a.FinishedAt,
		Modules: make([]ModuleSlot, len(cfg.Modules)), ServerTime: now,
	}
	for i, tm := range cfg.Modules {
		slot, err := s.slot(ctx, a, cfg, mods, tm, now)
		if err != nil {
			return AttemptState{}, err
		}
		out.Modules[i] = slot
	}
	return out, nil
}

func (s *Service) slot(ctx context.Context, a attemptRow, cfg tests.TestConfig, mods []moduleRow, tm tests.ModuleConfig, now time.Time) (ModuleSlot, error) {
	info, err := s.module(ctx, tm.ModuleID)
	if err != nil {
		return ModuleSlot{}, err
	}
	out := ModuleSlot{
		ID: tm.ID, Position: tm.Position, Name: info.module.Name, Type: info.module.Type, Intro: info.module.Intro,
		QuestionCount: len(info.questions), TimeLimitSec: tm.TimeLimitSec, State: ModuleNotStarted,
	}
	if m, ok := findModule(mods, tm.ID); ok {
		out.StartedAt, out.DeadlineAt, out.SubmittedAt = m.StartedAt, m.DeadlineAt, m.SubmittedAt
		out.State = ModuleInProgress
		if m.SubmittedAt != nil {
			out.State = ModuleSubmitted
		}
	}
	out.CanStart = canStart(a, cfg, mods, tm, now) == nil
	return out, nil
}

// canStart says why the module cannot be started now, or nil.
func canStart(a attemptRow, cfg tests.TestConfig, mods []moduleRow, tm tests.ModuleConfig, now time.Time) error {
	if a.Status == AttemptFinished {
		return errFinished
	}
	if !now.Before(cfg.DeadlineAt) {
		return errTestClosed
	}
	if m, ok := findModule(mods, tm.ID); ok {
		if m.SubmittedAt != nil {
			return errSubmitted
		}
		return nil // in progress: starting again resumes it
	}
	for _, m := range mods {
		if m.SubmittedAt == nil && m.StartedAt != nil {
			return errOtherOpen
		}
	}
	if cfg.Sequential {
		for _, earlier := range cfg.Modules {
			if earlier.Position >= tm.Position {
				continue
			}
			if m, ok := findModule(mods, earlier.ID); !ok || m.SubmittedAt == nil {
				return errOutOfOrder
			}
		}
	}
	return nil
}

// ---------- modules ----------

// StartModule starts a test module: the server sets its deadline,
// least(now + time limit, the test's deadline). Starting an open module
// again returns it unchanged.
func (s *Service) StartModule(ctx context.Context, id AttemptID, tmID tests.TestModuleID) (ModuleRun, error) {
	if err := s.settle(ctx, id); err != nil {
		return ModuleRun{}, err
	}
	err := s.repo.InTx(ctx, func(r *Repository) error {
		a, err := r.GetAttempt(ctx, id, true)
		if err != nil {
			return err
		}
		cfg, err := s.tests.Test(ctx, a.TestID)
		if err != nil {
			return err
		}
		tm, ok := findTestModule(cfg, tmID)
		if !ok {
			return errNoModule
		}
		mods, err := r.ListModules(ctx, id)
		if err != nil {
			return err
		}
		now := s.now()
		if err := canStart(a, cfg, mods, tm, now); err != nil {
			return err
		}
		if _, open := findModule(mods, tmID); open {
			return nil
		}
		info, err := s.module(ctx, tm.ModuleID)
		if err != nil {
			return err
		}
		order := make([]library.QuestionID, len(info.questions))
		for i, q := range info.questions {
			order[i] = q.ID
		}
		if info.module.Settings.ShuffleQuestions {
			rand.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] }) //nolint:gosec // order, not secrets
		}
		deadline := now.Add(time.Duration(tm.TimeLimitSec) * time.Second)
		if cfg.DeadlineAt.Before(deadline) {
			deadline = cfg.DeadlineAt
		}
		if _, err := r.StartModule(ctx, id, tmID, now, deadline, order); err != nil {
			return err
		}
		return s.scheduleFinalize(ctx, r, id, deadline.Add(Grace+time.Second))
	})
	if err != nil {
		return ModuleRun{}, err
	}
	return s.Module(ctx, id, tmID)
}

// Module returns an open module: questions in the candidate's order, saved
// answers and the deadline. A submitted module is conflict.
func (s *Service) Module(ctx context.Context, id AttemptID, tmID tests.TestModuleID) (ModuleRun, error) {
	if err := s.settle(ctx, id); err != nil {
		return ModuleRun{}, err
	}
	a, err := s.repo.GetAttempt(ctx, id, false)
	if err != nil {
		return ModuleRun{}, err
	}
	cfg, err := s.tests.Test(ctx, a.TestID)
	if err != nil {
		return ModuleRun{}, err
	}
	tm, ok := findTestModule(cfg, tmID)
	if !ok {
		return ModuleRun{}, errNoModule
	}
	mods, err := s.repo.ListModules(ctx, id)
	if err != nil {
		return ModuleRun{}, err
	}
	m, ok := findModule(mods, tmID)
	switch {
	case !ok:
		return ModuleRun{}, errNotStarted
	case m.SubmittedAt != nil:
		return ModuleRun{}, errSubmitted
	}
	now := s.now()
	slot, err := s.slot(ctx, a, cfg, mods, tm, now)
	if err != nil {
		return ModuleRun{}, err
	}
	info, err := s.module(ctx, tm.ModuleID)
	if err != nil {
		return ModuleRun{}, err
	}
	byID := map[library.QuestionID]library.CandidateQuestion{}
	for _, q := range info.questions {
		byID[q.ID] = q
	}
	out := ModuleRun{Module: slot, ServerTime: now, GraceSec: int(Grace / time.Second), Languages: []library.Language{}}
	for _, qid := range m.QuestionOrder {
		q, ok := byID[qid]
		if !ok {
			continue // removed from the library after the start; cannot happen on a locked module
		}
		out.Questions = append(out.Questions, candidateQuestion(q, m.ID, info.module.Settings.ShuffleOptions))
	}
	answers, err := s.repo.ListAnswers(ctx, m.ID)
	if err != nil {
		return ModuleRun{}, err
	}
	out.Answers = make([]SavedAnswer, 0, len(answers))
	for _, a := range answers {
		sa := SavedAnswer{QuestionID: a.QuestionID, Response: a.Response, TimeSpentSec: a.TimeSpentSec, UpdatedAt: a.UpdatedAt}
		if info.module.Type == library.ModuleProgramming {
			if sa.LastRunID, err = s.latest(ctx, a.ID, grading.KindRun); err != nil {
				return ModuleRun{}, err
			}
			if sa.LastSubmitID, err = s.latest(ctx, a.ID, grading.KindSubmit); err != nil {
				return ModuleRun{}, err
			}
		}
		out.Answers = append(out.Answers, sa)
	}
	if info.module.Type == library.ModuleProgramming {
		langs, err := s.lib.Languages(ctx)
		if err != nil {
			return ModuleRun{}, err
		}
		for _, l := range langs {
			if slices.Contains(tm.AllowedLanguageIDs, l.ID) {
				out.Languages = append(out.Languages, l)
			}
		}
	}
	return out, nil
}

func (s *Service) latest(ctx context.Context, answer grading.AnswerID, kind grading.Kind) (*grading.SubmissionID, error) {
	sub, err := s.subs.Latest(ctx, answer, kind)
	if apperr.Is(err, apperr.CodeNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sub.ID, nil
}

// candidateQuestion is the candidate's view of q; options are shuffled per
// module attempt, so a refresh shows the same order.
func candidateQuestion(q library.CandidateQuestion, moduleAttempt uuid.UUID, shuffle bool) Question {
	out := Question{
		ID: q.ID, Type: q.Type, Body: q.Body, ImageURL: q.ImageURL, MaxScore: q.MaxScore,
		Options: append([]library.CandidateOption{}, q.Options...), StarterCode: q.StarterCode,
		Samples: append([]library.SampleCase{}, q.Samples...), HiddenCaseCount: q.HiddenCaseCount,
		CPUTimeMs: q.CPUTimeMs, MemoryKB: q.MemoryKB,
	}
	if out.StarterCode == nil {
		out.StarterCode = map[string]string{}
	}
	if shuffle && len(out.Options) > 1 {
		seed := sha256.Sum256(append(moduleAttempt[:], q.ID.UUID().String()...))
		rng := rand.New(rand.NewPCG(binary.BigEndian.Uint64(seed[0:8]), binary.BigEndian.Uint64(seed[8:16]))) //nolint:gosec // order, not secrets
		rng.Shuffle(len(out.Options), func(i, j int) { out.Options[i], out.Options[j] = out.Options[j], out.Options[i] })
	}
	return out
}

// ---------- answers ----------

// SaveAnswer autosaves one answer while its module is open (until the
// deadline plus Grace); later it is refused with conflict and the module
// is submitted.
func (s *Service) SaveAnswer(ctx context.Context, id AttemptID, qid library.QuestionID, in SaveAnswer) (SavedAnswer, error) {
	if in.TimeSpentSec < 0 || in.TimeSpentSec > MaxTimeSpentSec {
		return SavedAnswer{}, apperr.Validation(map[string]string{"time_spent_sec": "must be between 0 and 86400"})
	}
	var out SavedAnswer
	var timeUp bool
	err := s.repo.InTx(ctx, func(r *Repository) error {
		w, err := s.writable(ctx, r, id, qid)
		if err != nil {
			timeUp = errors.Is(err, errTimeUp)
			return err
		}
		if err := checkResponse(w, in.Response); err != nil {
			return err
		}
		a, err := r.SaveAnswer(ctx, w.module.ID, qid, in.Response, in.TimeSpentSec)
		if err != nil {
			return err
		}
		out = SavedAnswer{QuestionID: qid, Response: a.Response, TimeSpentSec: a.TimeSpentSec, UpdatedAt: a.UpdatedAt}
		return nil
	})
	if timeUp {
		s.settleQuietly(ctx, id)
	}
	return out, err
}

// writable is a question the candidate may answer now, with its module.
type writable struct {
	module   moduleRow
	config   tests.ModuleConfig
	question library.CandidateQuestion
}

// writable locks the attempt and checks that qid's module is open.
func (s *Service) writable(ctx context.Context, r *Repository, id AttemptID, qid library.QuestionID) (writable, error) {
	a, err := r.GetAttempt(ctx, id, true)
	if err != nil {
		return writable{}, err
	}
	if a.Status == AttemptFinished {
		return writable{}, errFinished
	}
	mods, err := r.ListModules(ctx, id)
	if err != nil {
		return writable{}, err
	}
	var m moduleRow
	found := false
	for _, mm := range mods {
		if mm.has(qid) {
			m, found = mm, true
			break
		}
	}
	if !found {
		return writable{}, errNoQuestion
	}
	if m.SubmittedAt != nil {
		return writable{}, errSubmitted
	}
	if !m.open(s.now()) {
		return writable{}, errTimeUp
	}
	cfg, err := s.tests.Test(ctx, a.TestID)
	if err != nil {
		return writable{}, err
	}
	tm, ok := findTestModule(cfg, m.TestModuleID)
	if !ok {
		return writable{}, errNoModule
	}
	info, err := s.module(ctx, tm.ModuleID)
	if err != nil {
		return writable{}, err
	}
	for _, q := range info.questions {
		if q.ID == qid {
			return writable{module: m, config: tm, question: q}, nil
		}
	}
	return writable{}, errNoQuestion
}

func checkResponse(w writable, r Response) error {
	fields := map[string]string{}
	switch w.question.Type {
	case library.ModuleMCQ:
		if r.LanguageID != nil || r.Source != nil {
			fields["response"] = "a multiple-choice answer takes option_id only"
		}
		if r.OptionID != nil && !slices.ContainsFunc(w.question.Options, func(o library.CandidateOption) bool { return o.ID == *r.OptionID }) {
			fields["response.option_id"] = "is not an option of this question"
		}
	case library.ModuleProgramming:
		if r.OptionID != nil {
			fields["response.option_id"] = "is only for multiple-choice questions"
		}
		if r.LanguageID != nil && !slices.Contains(w.config.AllowedLanguageIDs, *r.LanguageID) {
			fields["response.language_id"] = "is not allowed in this module"
		}
		if r.Source != nil && len(*r.Source) > grading.MaxSourceBytes {
			fields["response.source"] = "must be at most 64 KB"
		}
	}
	if len(fields) > 0 {
		return apperr.Validation(fields)
	}
	return nil
}

// ---------- code ----------

// RunCode runs the candidate's code on the sample cases (or a custom
// input). M6 enforces the Run limits; the code is saved as the answer too.
func (s *Service) RunCode(ctx context.Context, id AttemptID, qid library.QuestionID, in CodeRequest) (grading.Submission, error) {
	return s.code(ctx, id, qid, in, grading.KindRun)
}

// SubmitCode sends the code for grading against every case; the latest
// submit before the module ends counts.
func (s *Service) SubmitCode(ctx context.Context, id AttemptID, qid library.QuestionID, in CodeRequest) (grading.Submission, error) {
	if in.CustomStdin != nil {
		return grading.Submission{}, apperr.Validation(map[string]string{"custom_stdin": "is only allowed on a run"})
	}
	return s.code(ctx, id, qid, in, grading.KindSubmit)
}

func (s *Service) code(ctx context.Context, id AttemptID, qid library.QuestionID, in CodeRequest, kind grading.Kind) (grading.Submission, error) {
	var out grading.Submission
	var timeUp bool
	resp := Response{LanguageID: &in.LanguageID, Source: &in.Source}
	check := func(r *Repository) (writable, error) {
		w, err := s.writable(ctx, r, id, qid)
		if err != nil {
			timeUp = errors.Is(err, errTimeUp)
			return w, err
		}
		if w.question.Type != library.ModuleProgramming {
			return w, apperr.Validation(map[string]string{"question_id": "is not a programming question"})
		}
		return w, checkResponse(w, resp)
	}
	// First save the code as the answer and commit, so M6's submission
	// (written on another connection) can reference the answer row.
	var a answerRow
	err := s.repo.InTx(ctx, func(r *Repository) error {
		w, err := check(r)
		if err != nil {
			return err
		}
		a, err = r.SaveAnswer(ctx, w.module.ID, qid, resp, 0)
		return err
	})
	if err == nil {
		// Then hold the attempt while M6 saves the submission, so a module
		// submit cannot slip between the deadline check and the new submit.
		err = s.repo.InTx(ctx, func(r *Repository) error {
			if _, err := check(r); err != nil {
				return err
			}
			sub, err := s.subs.Create(ctx, grading.NewSubmission{
				AnswerID: a.ID, QuestionID: qid, LanguageID: in.LanguageID, Source: in.Source, Kind: kind, CustomStdin: in.CustomStdin,
			})
			if err != nil {
				return err
			}
			out = sub.CandidateView()
			return nil
		})
	}
	if timeUp {
		s.settleQuietly(ctx, id)
	}
	return out, err
}

// Submission returns one of the candidate's runs or submits, hidden cases
// without their output.
func (s *Service) Submission(ctx context.Context, id AttemptID, subID grading.SubmissionID) (grading.Submission, error) {
	sub, err := s.subs.Get(ctx, subID)
	if err != nil {
		return grading.Submission{}, err
	}
	a, err := s.repo.GetAnswer(ctx, sub.AnswerID)
	if apperr.Is(err, apperr.CodeNotFound) {
		return grading.Submission{}, errNoSubmission
	}
	if err != nil {
		return grading.Submission{}, err
	}
	mods, err := s.repo.ListModules(ctx, id)
	if err != nil {
		return grading.Submission{}, err
	}
	if !slices.ContainsFunc(mods, func(m moduleRow) bool { return m.ID == a.ModuleAttemptID }) {
		return grading.Submission{}, errNoSubmission
	}
	return sub.CandidateView(), nil
}

// ---------- submitting and finishing ----------

// SubmitModule submits an open module and grades it; when it was the last
// one, the attempt finishes. Submitting again returns the state unchanged.
func (s *Service) SubmitModule(ctx context.Context, id AttemptID, tmID tests.TestModuleID) (AttemptState, error) {
	var finished *tests.InvitationID
	err := s.repo.InTx(ctx, func(r *Repository) error {
		a, err := r.GetAttempt(ctx, id, true)
		if err != nil {
			return err
		}
		if a.Status == AttemptFinished {
			return errFinished
		}
		cfg, err := s.tests.Test(ctx, a.TestID)
		if err != nil {
			return err
		}
		if _, ok := findTestModule(cfg, tmID); !ok {
			return errNoModule
		}
		mods, err := r.ListModules(ctx, id)
		if err != nil {
			return err
		}
		m, ok := findModule(mods, tmID)
		switch {
		case !ok:
			return errNotStarted
		case m.SubmittedAt != nil:
			return nil
		}
		now := s.now()
		reason := SubmitCandidate
		if m.expired(now) {
			reason = SubmitTimeUp
		}
		if err := s.submitModule(ctx, r, cfg, m, now, reason); err != nil {
			return err
		}
		done, err := s.finishIfDone(ctx, r, a, cfg, now)
		if done {
			finished = &a.InvitationID
		}
		return err
	})
	if err != nil {
		return AttemptState{}, err
	}
	if err := s.markCompleted(ctx, finished); err != nil {
		return AttemptState{}, err
	}
	return s.State(ctx, id)
}

// Finish ends the attempt now: an open module is submitted and modules
// never started score nothing. Finishing again changes nothing.
func (s *Service) Finish(ctx context.Context, id AttemptID) (AttemptState, error) {
	var finished *tests.InvitationID
	err := s.repo.InTx(ctx, func(r *Repository) error {
		a, err := r.GetAttempt(ctx, id, true)
		if err != nil {
			return err
		}
		finished = &a.InvitationID
		if a.Status == AttemptFinished {
			return nil
		}
		cfg, err := s.tests.Test(ctx, a.TestID)
		if err != nil {
			return err
		}
		return s.finishAttempt(ctx, r, a, cfg, s.now(), FinishCandidate)
	})
	if err != nil {
		return AttemptState{}, err
	}
	if err := s.markCompleted(ctx, finished); err != nil {
		return AttemptState{}, err
	}
	return s.State(ctx, id)
}

// Finalize is the finalize_attempt job: it submits modules past their
// deadline and grace, finishes the attempt when every module is submitted
// or the test's deadline has passed, and marks a finished attempt's
// invitation completed. It is safe to run any number of times.
func (s *Service) Finalize(ctx context.Context, id AttemptID) error {
	var finished *tests.InvitationID
	err := s.repo.InTx(ctx, func(r *Repository) error {
		a, err := r.GetAttempt(ctx, id, true)
		if err != nil {
			return err
		}
		if a.Status == AttemptFinished {
			finished = &a.InvitationID
			return nil
		}
		cfg, err := s.tests.Test(ctx, a.TestID)
		if err != nil {
			return err
		}
		now := s.now()
		mods, err := r.ListModules(ctx, id)
		if err != nil {
			return err
		}
		for _, m := range mods {
			if m.expired(now) {
				if err := s.submitModule(ctx, r, cfg, m, now, SubmitTimeUp); err != nil {
					return err
				}
			}
		}
		if !now.Before(cfg.DeadlineAt.Add(Grace)) {
			finished = &a.InvitationID
			return s.finishAttempt(ctx, r, a, cfg, now, FinishDeadline)
		}
		done, err := s.finishIfDone(ctx, r, a, cfg, now)
		if done {
			finished = &a.InvitationID
		}
		return err
	})
	if err != nil {
		return err
	}
	return s.markCompleted(ctx, finished)
}

// settle runs Finalize when something is due: a module past its grace, the
// test's deadline, or every module submitted. Reads call it so a candidate
// never sees an open module whose time is up, even before the job runs.
func (s *Service) settle(ctx context.Context, id AttemptID) error {
	a, err := s.repo.GetAttempt(ctx, id, false)
	if err != nil || a.Status == AttemptFinished {
		return err
	}
	cfg, err := s.tests.Test(ctx, a.TestID)
	if err != nil {
		return err
	}
	mods, err := s.repo.ListModules(ctx, id)
	if err != nil {
		return err
	}
	now := s.now()
	due := !now.Before(cfg.DeadlineAt.Add(Grace)) || allSubmitted(cfg, mods)
	for _, m := range mods {
		due = due || m.expired(now)
	}
	if !due {
		return nil
	}
	return s.Finalize(ctx, id)
}

func (s *Service) settleQuietly(ctx context.Context, id AttemptID) {
	if err := s.settle(ctx, id); err != nil {
		slog.WarnContext(ctx, "auto-submit after the deadline failed; finalize_attempt will retry", "attempt_id", id.String(), "error", err)
	}
}

func (s *Service) markCompleted(ctx context.Context, inv *tests.InvitationID) error {
	if inv == nil {
		return nil
	}
	return s.tests.MarkCompleted(ctx, *inv)
}

// finishIfDone finishes the attempt when every module is submitted.
func (s *Service) finishIfDone(ctx context.Context, r *Repository, a attemptRow, cfg tests.TestConfig, now time.Time) (bool, error) {
	mods, err := r.ListModules(ctx, a.ID)
	if err != nil || !allSubmitted(cfg, mods) {
		return false, err
	}
	return true, s.finishAttempt(ctx, r, a, cfg, now, FinishAllSubmitted)
}

// finishAttempt submits any open module, records modules never started and
// stores the attempt's totals. The attempt must be locked.
func (s *Service) finishAttempt(ctx context.Context, r *Repository, a attemptRow, cfg tests.TestConfig, now time.Time, reason FinishReason) error {
	mods, err := r.ListModules(ctx, a.ID)
	if err != nil {
		return err
	}
	for _, tm := range cfg.Modules {
		m, ok := findModule(mods, tm.ID)
		switch {
		case !ok:
			info, err := s.module(ctx, tm.ModuleID)
			if err != nil {
				return err
			}
			possible := 0.0
			for _, q := range info.questions {
				possible += q.MaxScore
			}
			if _, err := r.RecordUnstarted(ctx, a.ID, tm.ID, now, grading.ScoreModule(0, possible, tm.PassingGrade)); err != nil {
				return err
			}
		case m.SubmittedAt == nil:
			if err := s.submitModule(ctx, r, cfg, m, now, SubmitTestFinished); err != nil {
				return err
			}
		}
	}
	total, err := s.testScore(ctx, r, a.ID)
	if err != nil {
		return err
	}
	if err := r.FinishAttempt(ctx, a.ID, now, reason, total); err != nil {
		return err
	}
	// Marks the invitation completed even if the caller's own call fails.
	return s.scheduleFinalize(ctx, r, a.ID, time.Time{})
}

// submitModule grades a module's answers and records its score. MCQ is
// graded now; a programming answer whose latest submit is still grading
// scores when M6 reports it (SubmissionGraded).
func (s *Service) submitModule(ctx context.Context, r *Repository, cfg tests.TestConfig, m moduleRow, now time.Time, reason SubmitReason) error {
	tm, ok := findTestModule(cfg, m.TestModuleID)
	if !ok {
		return errNoModule
	}
	answers, err := r.ListAnswers(ctx, m.ID)
	if err != nil {
		return err
	}
	byQ := map[library.QuestionID]answerRow{}
	for _, a := range answers {
		byQ[a.QuestionID] = a
	}
	var earned, possible float64
	for _, qid := range m.QuestionOrder {
		q, err := s.lib.GradingView(ctx, qid)
		if err != nil {
			return err
		}
		possible += q.MaxScore
		a, ok := byQ[qid]
		if !ok {
			if a, err = r.EnsureAnswer(ctx, m.ID, qid); err != nil {
				return err
			}
		}
		ga := grading.Answer{ID: a.ID, SelectedOptionID: a.Response.OptionID}
		if q.Type == library.ModuleProgramming {
			ga.SelectedOptionID = nil
			if ga.SubmissionID, err = s.latest(ctx, a.ID, grading.KindSubmit); err != nil {
				return err
			}
		}
		pts, pending, err := s.graders.Grade(ctx, q, ga)
		if err != nil {
			return err
		}
		var score *float64
		if !pending {
			score = &pts
			earned += pts
		}
		if err := r.SetAnswerScore(ctx, a.ID, score); err != nil {
			return err
		}
	}
	return r.SubmitModule(ctx, m.ID, now, reason, grading.ScoreModule(earned, possible, tm.PassingGrade))
}

// testScore combines the attempt's submitted module scores.
func (s *Service) testScore(ctx context.Context, r *Repository, id AttemptID) (grading.TestScore, error) {
	mods, err := r.ListModules(ctx, id)
	if err != nil {
		return grading.TestScore{}, err
	}
	scores := make([]grading.ModuleScore, 0, len(mods))
	for _, m := range mods {
		scores = append(scores, moduleScore(m))
	}
	return grading.ScoreTest(scores), nil
}

func moduleScore(m moduleRow) grading.ModuleScore {
	var out grading.ModuleScore
	if m.Earned != nil {
		out.Earned = *m.Earned
	}
	if m.MaxScore != nil {
		out.Possible = *m.MaxScore
	}
	if m.Score != nil {
		out.Percent = *m.Score
	}
	out.Passed = m.Passed != nil && *m.Passed
	return out
}

// scheduleFinalize queues finalize_attempt at (zero: now) in r's
// transaction. Without a job queue (the worker, some tests) it does
// nothing: candidate requests still settle expired modules.
func (s *Service) scheduleFinalize(ctx context.Context, r *Repository, id AttemptID, at time.Time) error {
	if s.jobs == nil || r.Tx() == nil {
		return nil
	}
	cid, err := identity.CompanyFromContext(ctx)
	if err != nil {
		return err
	}
	opts := &river.InsertOpts{}
	if !at.IsZero() {
		opts.ScheduledAt = at
	}
	_, err = s.jobs.InsertTx(ctx, r.Tx(), FinalizeAttemptArgs{CompanyID: cid.UUID(), AttemptID: id.UUID()}, opts)
	return err
}

// ---------- helpers ----------

func findModule(mods []moduleRow, tm tests.TestModuleID) (moduleRow, bool) {
	for _, m := range mods {
		if m.TestModuleID == tm {
			return m, true
		}
	}
	return moduleRow{}, false
}

func findTestModule(cfg tests.TestConfig, id tests.TestModuleID) (tests.ModuleConfig, bool) {
	for _, m := range cfg.Modules {
		if m.ID == id {
			return m, true
		}
	}
	return tests.ModuleConfig{}, false
}

func allSubmitted(cfg tests.TestConfig, mods []moduleRow) bool {
	for _, tm := range cfg.Modules {
		if m, ok := findModule(mods, tm.ID); !ok || m.SubmittedAt == nil {
			return false
		}
	}
	return len(cfg.Modules) > 0
}

// ---------- module cache ----------

// moduleInfo is a library module and its candidate questions. A published
// test's modules are locked (M3 refuses edits), so they are cached briefly.
type moduleInfo struct {
	module    library.Module
	questions []library.CandidateQuestion
}

type moduleKey struct {
	company identity.CompanyID
	module  library.ModuleID
}

type moduleEntry struct {
	info    moduleInfo
	expires time.Time
}

type moduleCache struct {
	mu      sync.Mutex
	entries map[moduleKey]moduleEntry
}

const moduleCacheTTL = 5 * time.Minute

func (s *Service) module(ctx context.Context, id library.ModuleID) (moduleInfo, error) {
	cid, err := identity.CompanyFromContext(ctx)
	if err != nil {
		return moduleInfo{}, err
	}
	key := moduleKey{company: cid, module: id}
	now := time.Now()
	s.modules.mu.Lock()
	e, ok := s.modules.entries[key]
	s.modules.mu.Unlock()
	if ok && now.Before(e.expires) {
		return e.info, nil
	}
	m, err := s.lib.GetModule(ctx, id)
	if err != nil {
		return moduleInfo{}, err
	}
	qs, err := s.lib.CandidateView(ctx, id)
	if err != nil {
		return moduleInfo{}, err
	}
	info := moduleInfo{module: m, questions: qs}
	if m.Locked() {
		s.modules.mu.Lock()
		for k, old := range s.modules.entries { // drop expired entries as we go
			if !now.Before(old.expires) {
				delete(s.modules.entries, k)
			}
		}
		s.modules.entries[key] = moduleEntry{info: info, expires: now.Add(moduleCacheTTL)}
		s.modules.mu.Unlock()
	}
	return info, nil
}
