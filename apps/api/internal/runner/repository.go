package runner

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/assessment-platform/api/db/sqlc"
	"github.com/assessment-platform/api/internal/grading"
	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/platform"
	"github.com/assessment-platform/api/internal/platform/apperr"
	"github.com/assessment-platform/api/internal/tests"
)

// Repository is M5's data access. Every method takes the company from
// identity.CompanyFromContext. It decides nothing.
type Repository struct {
	db *platform.DB // nil inside a transaction
	tx pgx.Tx       // set inside a transaction
	q  *sqlc.Queries
}

// NewRepository returns the Postgres repository.
func NewRepository(db *platform.DB) *Repository {
	return &Repository{db: db, q: sqlc.New(db)}
}

// InTx runs fn with a Repository bound to one transaction.
func (r *Repository) InTx(ctx context.Context, fn func(*Repository) error) error {
	if r.db == nil {
		return fn(r)
	}
	return r.db.InTx(ctx, func(tx pgx.Tx) error {
		return fn(&Repository{tx: tx, q: r.q.WithTx(tx)})
	})
}

// Tx is the current transaction, for enqueuing jobs in it; nil outside InTx.
func (r *Repository) Tx() pgx.Tx { return r.tx }

func company(ctx context.Context) (uuid.UUID, error) {
	cid, err := identity.CompanyFromContext(ctx)
	return cid.UUID(), err
}

// ---------- rows ----------

type attemptRow struct {
	ID            AttemptID
	InvitationID  tests.InvitationID
	TestID        tests.TestID
	Status        AttemptStatus
	StartedAt     time.Time
	FinishedAt    *time.Time
	FinishReason  *FinishReason
	TotalEarned   *float64
	TotalPossible *float64
	TotalScore    *float64
	Passed        *bool
}

func toAttempt(a sqlc.Attempt) attemptRow {
	out := attemptRow{
		ID: AttemptID(a.ID), InvitationID: tests.InvitationID(a.InvitationID), TestID: tests.TestID(a.TestID),
		Status: AttemptStatus(a.Status), StartedAt: a.StartedAt, FinishedAt: a.FinishedAt,
		TotalEarned: a.TotalEarned, TotalPossible: a.TotalPossible, TotalScore: a.TotalScore, Passed: boolPtr(a.Passed),
	}
	if a.FinishReason.Valid {
		r := FinishReason(a.FinishReason.String)
		out.FinishReason = &r
	}
	return out
}

type moduleRow struct {
	ID            uuid.UUID
	AttemptID     AttemptID
	TestModuleID  tests.TestModuleID
	StartedAt     *time.Time
	DeadlineAt    *time.Time
	SubmittedAt   *time.Time
	SubmitReason  *SubmitReason
	QuestionOrder []library.QuestionID
	Earned        *float64
	MaxScore      *float64
	Score         *float64
	Passed        *bool
}

func toModule(m sqlc.ModuleAttempt) moduleRow {
	out := moduleRow{
		ID: m.ID, AttemptID: AttemptID(m.AttemptID), TestModuleID: tests.TestModuleID(m.TestModuleID),
		StartedAt: m.StartedAt, DeadlineAt: m.DeadlineAt, SubmittedAt: m.SubmittedAt,
		QuestionOrder: make([]library.QuestionID, len(m.QuestionOrder)),
		Earned:        m.Earned, MaxScore: m.MaxScore, Score: m.Score, Passed: boolPtr(m.Passed),
	}
	for i, q := range m.QuestionOrder {
		out.QuestionOrder[i] = library.QuestionID(q)
	}
	if m.SubmitReason.Valid {
		r := SubmitReason(m.SubmitReason.String)
		out.SubmitReason = &r
	}
	return out
}

// open reports whether answers are still accepted at now.
func (m moduleRow) open(now time.Time) bool {
	return m.StartedAt != nil && m.SubmittedAt == nil && now.Before(m.DeadlineAt.Add(Grace))
}

// expired reports whether the module is open on paper but past its grace.
func (m moduleRow) expired(now time.Time) bool {
	return m.StartedAt != nil && m.SubmittedAt == nil && !now.Before(m.DeadlineAt.Add(Grace))
}

func (m moduleRow) has(q library.QuestionID) bool {
	for _, id := range m.QuestionOrder {
		if id == q {
			return true
		}
	}
	return false
}

type answerRow struct {
	ID              grading.AnswerID
	ModuleAttemptID uuid.UUID
	QuestionID      library.QuestionID
	Response        Response
	Score           *float64
	TimeSpentSec    int
	UpdatedAt       time.Time
}

func toAnswer(a sqlc.Answer) answerRow {
	return answerRow{
		ID: a.ID, ModuleAttemptID: a.ModuleAttemptID, QuestionID: library.QuestionID(a.QuestionID),
		Response: decodeResponse(a.Response), Score: a.Score, TimeSpentSec: int(a.TimeSpentSec), UpdatedAt: a.UpdatedAt,
	}
}

// ---------- attempts ----------

// EnsureAttempt returns the invitation's attempt, creating it on first open.
// created reports whether this call made it.
func (r *Repository) EnsureAttempt(ctx context.Context, inv tests.ResolvedInvitation) (attemptRow, bool, error) {
	cid, err := company(ctx)
	if err != nil {
		return attemptRow{}, false, err
	}
	n, err := r.q.CreateAttempt(ctx, sqlc.CreateAttemptParams{CompanyID: cid, InvitationID: inv.ID.UUID(), TestID: inv.TestID.UUID()})
	if err != nil {
		return attemptRow{}, false, mapErr(err, "attempt")
	}
	a, err := r.q.GetAttemptByInvitation(ctx, sqlc.GetAttemptByInvitationParams{CompanyID: cid, InvitationID: inv.ID.UUID()})
	if err != nil {
		return attemptRow{}, false, mapErr(err, "attempt")
	}
	return toAttempt(a), n == 1, nil
}

// GetAttempt returns an attempt; forUpdate locks it until the transaction ends.
func (r *Repository) GetAttempt(ctx context.Context, id AttemptID, forUpdate bool) (attemptRow, error) {
	cid, err := company(ctx)
	if err != nil {
		return attemptRow{}, err
	}
	var a sqlc.Attempt
	if forUpdate {
		a, err = r.q.GetAttemptForUpdate(ctx, sqlc.GetAttemptForUpdateParams{CompanyID: cid, ID: id.UUID()})
	} else {
		a, err = r.q.GetAttempt(ctx, sqlc.GetAttemptParams{CompanyID: cid, ID: id.UUID()})
	}
	if err != nil {
		return attemptRow{}, mapErr(err, "attempt")
	}
	return toAttempt(a), nil
}

// ListAttemptsByTest returns a test's attempts, oldest first.
func (r *Repository) ListAttemptsByTest(ctx context.Context, testID tests.TestID) ([]attemptRow, error) {
	cid, err := company(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := r.q.ListAttemptsByTest(ctx, sqlc.ListAttemptsByTestParams{CompanyID: cid, TestID: testID.UUID()})
	if err != nil {
		return nil, err
	}
	out := make([]attemptRow, len(rows))
	for i, a := range rows {
		out[i] = toAttempt(a)
	}
	return out, nil
}

// FinishAttempt marks an in-progress attempt finished with its totals.
func (r *Repository) FinishAttempt(ctx context.Context, id AttemptID, at time.Time, reason FinishReason, t grading.TestScore) error {
	cid, err := company(ctx)
	if err != nil {
		return err
	}
	_, err = r.q.FinishAttempt(ctx, sqlc.FinishAttemptParams{
		CompanyID: cid, ID: id.UUID(), FinishedAt: &at, FinishReason: pgtype.Text{String: string(reason), Valid: true},
		TotalEarned: &t.Earned, TotalPossible: &t.Possible, TotalScore: &t.Percent, Passed: pgtype.Bool{Bool: t.Passed, Valid: true},
	})
	return err
}

// SetAttemptTotals updates a finished attempt's totals after a re-grade.
func (r *Repository) SetAttemptTotals(ctx context.Context, id AttemptID, t grading.TestScore) error {
	cid, err := company(ctx)
	if err != nil {
		return err
	}
	return r.q.SetAttemptTotals(ctx, sqlc.SetAttemptTotalsParams{
		CompanyID: cid, ID: id.UUID(),
		TotalEarned: &t.Earned, TotalPossible: &t.Possible, TotalScore: &t.Percent, Passed: pgtype.Bool{Bool: t.Passed, Valid: true},
	})
}

// ---------- module attempts ----------

// StartModule records a module's start and deadline.
func (r *Repository) StartModule(ctx context.Context, attempt AttemptID, tm tests.TestModuleID, start, deadline time.Time, order []library.QuestionID) (moduleRow, error) {
	cid, err := company(ctx)
	if err != nil {
		return moduleRow{}, err
	}
	ids := make([]uuid.UUID, len(order))
	for i, q := range order {
		ids[i] = q.UUID()
	}
	m, err := r.q.StartModuleAttempt(ctx, sqlc.StartModuleAttemptParams{
		CompanyID: cid, AttemptID: attempt.UUID(), TestModuleID: tm.UUID(), StartedAt: &start, DeadlineAt: &deadline, QuestionOrder: ids,
	})
	if err != nil {
		return moduleRow{}, mapErr(err, "module attempt")
	}
	return toModule(m), nil
}

// RecordUnstarted records a module never opened, scored as earned nothing.
func (r *Repository) RecordUnstarted(ctx context.Context, attempt AttemptID, tm tests.TestModuleID, at time.Time, s grading.ModuleScore) (moduleRow, error) {
	cid, err := company(ctx)
	if err != nil {
		return moduleRow{}, err
	}
	m, err := r.q.CreateUnstartedModuleAttempt(ctx, sqlc.CreateUnstartedModuleAttemptParams{
		CompanyID: cid, AttemptID: attempt.UUID(), TestModuleID: tm.UUID(), SubmittedAt: &at,
		Earned: &s.Earned, MaxScore: &s.Possible, Score: &s.Percent, Passed: pgtype.Bool{Bool: s.Passed, Valid: true},
	})
	if err != nil {
		return moduleRow{}, mapErr(err, "module attempt")
	}
	return toModule(m), nil
}

// ListModules returns an attempt's module attempts.
func (r *Repository) ListModules(ctx context.Context, attempt AttemptID) ([]moduleRow, error) {
	cid, err := company(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := r.q.ListModuleAttempts(ctx, sqlc.ListModuleAttemptsParams{CompanyID: cid, AttemptID: attempt.UUID()})
	if err != nil {
		return nil, err
	}
	out := make([]moduleRow, len(rows))
	for i, m := range rows {
		out[i] = toModule(m)
	}
	return out, nil
}

// GetModule returns one module attempt.
func (r *Repository) GetModule(ctx context.Context, id uuid.UUID) (moduleRow, error) {
	cid, err := company(ctx)
	if err != nil {
		return moduleRow{}, err
	}
	m, err := r.q.GetModuleAttempt(ctx, sqlc.GetModuleAttemptParams{CompanyID: cid, ID: id})
	if err != nil {
		return moduleRow{}, mapErr(err, "module attempt")
	}
	return toModule(m), nil
}

// SubmitModule records a module's submission and score.
func (r *Repository) SubmitModule(ctx context.Context, id uuid.UUID, at time.Time, reason SubmitReason, s grading.ModuleScore) error {
	cid, err := company(ctx)
	if err != nil {
		return err
	}
	_, err = r.q.SubmitModuleAttempt(ctx, sqlc.SubmitModuleAttemptParams{
		CompanyID: cid, ID: id, SubmittedAt: &at, SubmitReason: pgtype.Text{String: string(reason), Valid: true},
		Earned: &s.Earned, MaxScore: &s.Possible, Score: &s.Percent, Passed: pgtype.Bool{Bool: s.Passed, Valid: true},
	})
	return err
}

// SetModuleScore updates a submitted module's score after a re-grade.
func (r *Repository) SetModuleScore(ctx context.Context, id uuid.UUID, s grading.ModuleScore) error {
	cid, err := company(ctx)
	if err != nil {
		return err
	}
	return r.q.SetModuleScore(ctx, sqlc.SetModuleScoreParams{
		CompanyID: cid, ID: id, Earned: &s.Earned, MaxScore: &s.Possible, Score: &s.Percent, Passed: pgtype.Bool{Bool: s.Passed, Valid: true},
	})
}

// ---------- answers ----------

// SaveAnswer writes a response (autosave), keeping the larger time spent.
func (r *Repository) SaveAnswer(ctx context.Context, module uuid.UUID, q library.QuestionID, resp Response, timeSpent int) (answerRow, error) {
	cid, err := company(ctx)
	if err != nil {
		return answerRow{}, err
	}
	raw, err := json.Marshal(resp)
	if err != nil {
		return answerRow{}, err
	}
	a, err := r.q.SaveAnswer(ctx, sqlc.SaveAnswerParams{
		CompanyID: cid, ModuleAttemptID: module, QuestionID: q.UUID(), Response: raw, TimeSpentSec: int32(timeSpent), //nolint:gosec // capped at MaxTimeSpentSec
	})
	if err != nil {
		return answerRow{}, mapErr(err, "answer")
	}
	return toAnswer(a), nil
}

// EnsureAnswer returns the question's answer, creating a blank one.
func (r *Repository) EnsureAnswer(ctx context.Context, module uuid.UUID, q library.QuestionID) (answerRow, error) {
	cid, err := company(ctx)
	if err != nil {
		return answerRow{}, err
	}
	a, err := r.q.EnsureAnswer(ctx, sqlc.EnsureAnswerParams{CompanyID: cid, ModuleAttemptID: module, QuestionID: q.UUID()})
	if err != nil {
		return answerRow{}, mapErr(err, "answer")
	}
	return toAnswer(a), nil
}

// ListAnswers returns a module attempt's answers.
func (r *Repository) ListAnswers(ctx context.Context, module uuid.UUID) ([]answerRow, error) {
	cid, err := company(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := r.q.ListAnswers(ctx, sqlc.ListAnswersParams{CompanyID: cid, ModuleAttemptID: module})
	if err != nil {
		return nil, err
	}
	return toAnswers(rows), nil
}

// ListAttemptAnswers returns every answer of an attempt.
func (r *Repository) ListAttemptAnswers(ctx context.Context, attempt AttemptID) ([]answerRow, error) {
	cid, err := company(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := r.q.ListAttemptAnswers(ctx, sqlc.ListAttemptAnswersParams{CompanyID: cid, AttemptID: attempt.UUID()})
	if err != nil {
		return nil, err
	}
	return toAnswers(rows), nil
}

func toAnswers(rows []sqlc.Answer) []answerRow {
	out := make([]answerRow, len(rows))
	for i, a := range rows {
		out[i] = toAnswer(a)
	}
	return out
}

// GetAnswer returns one answer.
func (r *Repository) GetAnswer(ctx context.Context, id grading.AnswerID) (answerRow, error) {
	cid, err := company(ctx)
	if err != nil {
		return answerRow{}, err
	}
	a, err := r.q.GetAnswer(ctx, sqlc.GetAnswerParams{CompanyID: cid, ID: id})
	if err != nil {
		return answerRow{}, mapErr(err, "answer")
	}
	return toAnswer(a), nil
}

// SetAnswerScore sets an answer's points (nil: not graded yet).
func (r *Repository) SetAnswerScore(ctx context.Context, id grading.AnswerID, score *float64) error {
	cid, err := company(ctx)
	if err != nil {
		return err
	}
	return r.q.SetAnswerScore(ctx, sqlc.SetAnswerScoreParams{CompanyID: cid, ID: id, Score: score})
}

// ---------- idempotency keys ----------

// StoredResponse is a write's response kept under its Idempotency-Key.
type StoredResponse struct {
	Status int
	Body   []byte
}

// GetIdempotent returns the response stored under key, or ok=false.
func (r *Repository) GetIdempotent(ctx context.Context, attempt AttemptID, key string) (StoredResponse, bool, error) {
	cid, err := company(ctx)
	if err != nil {
		return StoredResponse{}, false, err
	}
	row, err := r.q.GetIdempotencyKey(ctx, sqlc.GetIdempotencyKeyParams{CompanyID: cid, AttemptID: attempt.UUID(), Key: key})
	if errors.Is(err, pgx.ErrNoRows) {
		return StoredResponse{}, false, nil
	}
	if err != nil {
		return StoredResponse{}, false, err
	}
	return StoredResponse{Status: int(row.StatusCode), Body: row.Body}, true, nil
}

// SaveIdempotent stores a response under key; the first one stored wins.
func (r *Repository) SaveIdempotent(ctx context.Context, attempt AttemptID, key string, s StoredResponse) error {
	cid, err := company(ctx)
	if err != nil {
		return err
	}
	return r.q.SaveIdempotencyKey(ctx, sqlc.SaveIdempotencyKeyParams{
		CompanyID: cid, AttemptID: attempt.UUID(), Key: key, StatusCode: int32(s.Status), Body: s.Body, //nolint:gosec // an HTTP status
	})
}

// ---------- helpers ----------

func boolPtr(b pgtype.Bool) *bool {
	if !b.Valid {
		return nil
	}
	v := b.Bool
	return &v
}

func mapErr(err error, what string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.Wrap(err, apperr.CodeNotFound, what+" not found")
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505": // unique_violation
			return apperr.Wrap(err, apperr.CodeConflict, what+" already exists")
		case "23503", "23514": // foreign_key_violation, check_violation
			return apperr.Wrap(err, apperr.CodeValidation, what+" is invalid")
		}
	}
	return err
}
