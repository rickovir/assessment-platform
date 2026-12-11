package grading

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/assessment-platform/api/db/sqlc"
	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/platform"
	"github.com/assessment-platform/api/internal/platform/apperr"
)

// Repository is M6's data access. Every method takes the company from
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

func (r *Repository) CreateSubmission(ctx context.Context, in NewSubmission) (Submission, error) {
	cid, err := company(ctx)
	if err != nil {
		return Submission{}, err
	}
	row, err := r.q.CreateSubmission(ctx, sqlc.CreateSubmissionParams{
		CompanyID: cid, AnswerID: in.AnswerID, QuestionID: in.QuestionID.UUID(),
		LanguageID: int32(in.LanguageID), Kind: string(in.Kind), Source: in.Source, CustomStdin: text(in.CustomStdin),
	})
	if err != nil {
		return Submission{}, mapErr(err)
	}
	return toSubmission(row), nil
}

// GetSubmission returns a submission without its cases. forUpdate locks the
// row until the transaction ends.
func (r *Repository) GetSubmission(ctx context.Context, id SubmissionID, forUpdate bool) (Submission, error) {
	cid, err := company(ctx)
	if err != nil {
		return Submission{}, err
	}
	var row sqlc.CodeSubmission
	if forUpdate {
		row, err = r.q.GetSubmissionForUpdate(ctx, sqlc.GetSubmissionForUpdateParams{CompanyID: cid, ID: id.UUID()})
	} else {
		row, err = r.q.GetSubmission(ctx, sqlc.GetSubmissionParams{CompanyID: cid, ID: id.UUID()})
	}
	if err != nil {
		return Submission{}, mapErr(err)
	}
	return toSubmission(row), nil
}

func (r *Repository) LatestSubmission(ctx context.Context, answerID AnswerID, kind Kind) (Submission, error) {
	cid, err := company(ctx)
	if err != nil {
		return Submission{}, err
	}
	row, err := r.q.LatestSubmission(ctx, sqlc.LatestSubmissionParams{CompanyID: cid, AnswerID: answerID, Kind: string(kind)})
	if err != nil {
		return Submission{}, mapErr(err)
	}
	return toSubmission(row), nil
}

// RunStats returns how many runs an answer made and when the last began
// (the zero time when none).
func (r *Repository) RunStats(ctx context.Context, answerID AnswerID) (int, time.Time, error) {
	cid, err := company(ctx)
	if err != nil {
		return 0, time.Time{}, err
	}
	row, err := r.q.RunStats(ctx, sqlc.RunStatsParams{CompanyID: cid, AnswerID: answerID})
	if err != nil {
		return 0, time.Time{}, err
	}
	if row.Runs == 0 {
		return 0, time.Time{}, nil
	}
	return int(row.Runs), row.LastAt, nil
}

// StartSubmission marks the submission running at revision; false when the
// revision is no longer current or grading already finished.
func (r *Repository) StartSubmission(ctx context.Context, id SubmissionID, revision int) (bool, error) {
	cid, err := company(ctx)
	if err != nil {
		return false, err
	}
	n, err := r.q.StartSubmission(ctx, sqlc.StartSubmissionParams{CompanyID: cid, ID: id.UUID(), Revision: int32(revision)}) //nolint:gosec // small counter
	return n == 1, err
}

func (r *Repository) SetBatch(ctx context.Context, id SubmissionID, revision int, batch string) error {
	cid, err := company(ctx)
	if err != nil {
		return err
	}
	_, err = r.q.SetSubmissionBatch(ctx, sqlc.SetSubmissionBatchParams{
		CompanyID: cid, ID: id.UUID(), Revision: int32(revision), BatchID: pgtype.Text{String: batch, Valid: true}, //nolint:gosec // small counter
	})
	return err
}

// finish is a submission's final state.
type finish struct {
	Status   Status
	Score    *float64
	MaxScore *float64
	Error    *string
	GradedAt *time.Time
	Cases    []CaseResult
}

// FinishSubmission records the result of revision and replaces the case
// results. It returns false, and changes nothing, when a re-grade made
// revision stale. Call it inside InTx.
func (r *Repository) FinishSubmission(ctx context.Context, id SubmissionID, revision int, f finish) (Submission, bool, error) {
	cid, err := company(ctx)
	if err != nil {
		return Submission{}, false, err
	}
	cur, err := r.GetSubmission(ctx, id, true)
	if err != nil {
		return Submission{}, false, err
	}
	if cur.Revision != revision {
		return cur, false, nil
	}
	if err := r.q.DeleteCaseResults(ctx, sqlc.DeleteCaseResultsParams{CompanyID: cid, SubmissionID: id.UUID()}); err != nil {
		return Submission{}, false, err
	}
	for _, c := range f.Cases {
		p := sqlc.InsertCaseResultParams{
			CompanyID: cid, SubmissionID: id.UUID(), Position: int32(c.Position), IsSample: c.IsSample, //nolint:gosec // M3 caps cases at 20
			Weight: c.Weight, Judge0Token: c.Judge0Token, Status: string(c.Status),
			TimeMs: int32(c.TimeMs), MemoryKb: int32(c.MemoryKB), Stdout: c.Stdout, Stderr: c.Stderr, //nolint:gosec // bounded by the sandbox limits
			CompileOutput: c.CompileOutput, Message: c.Message, Truncated: c.Truncated,
		}
		if c.TestCaseID != nil {
			p.TestCaseID = uuid.NullUUID{UUID: *c.TestCaseID, Valid: true}
		}
		if err := r.q.InsertCaseResult(ctx, p); err != nil {
			return Submission{}, false, err
		}
	}
	row, err := r.q.FinishSubmission(ctx, sqlc.FinishSubmissionParams{
		CompanyID: cid, ID: id.UUID(), Revision: int32(revision), Status: string(f.Status), //nolint:gosec // small counter
		Score: f.Score, MaxScore: f.MaxScore, Error: text(f.Error), GradedAt: f.GradedAt,
	})
	if err != nil {
		return Submission{}, false, mapErr(err)
	}
	s := toSubmission(row)
	s.Cases = f.Cases
	return s, true, nil
}

// RequeueSubmission starts a new revision: queued, result and cases cleared.
func (r *Repository) RequeueSubmission(ctx context.Context, id SubmissionID) (Submission, error) {
	cid, err := company(ctx)
	if err != nil {
		return Submission{}, err
	}
	row, err := r.q.RequeueSubmission(ctx, sqlc.RequeueSubmissionParams{CompanyID: cid, ID: id.UUID()})
	if err != nil {
		return Submission{}, mapErr(err)
	}
	if err := r.q.DeleteCaseResults(ctx, sqlc.DeleteCaseResultsParams{CompanyID: cid, SubmissionID: id.UUID()}); err != nil {
		return Submission{}, err
	}
	return toSubmission(row), nil
}

func (r *Repository) ListCases(ctx context.Context, id SubmissionID) ([]CaseResult, error) {
	cid, err := company(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := r.q.ListCaseResults(ctx, sqlc.ListCaseResultsParams{CompanyID: cid, SubmissionID: id.UUID()})
	if err != nil {
		return nil, err
	}
	out := make([]CaseResult, len(rows))
	for i, row := range rows {
		c := CaseResult{
			Position: int(row.Position), IsSample: row.IsSample, Weight: row.Weight, Status: CaseStatus(row.Status),
			TimeMs: int(row.TimeMs), MemoryKB: int(row.MemoryKb), Stdout: row.Stdout, Stderr: row.Stderr,
			CompileOutput: row.CompileOutput, Message: row.Message, Truncated: row.Truncated, Judge0Token: row.Judge0Token,
		}
		c.Passed = c.Status == CaseAccepted
		if row.TestCaseID.Valid {
			id := row.TestCaseID.UUID
			c.TestCaseID = &id
		}
		out[i] = c
	}
	return out, nil
}

func toSubmission(row sqlc.CodeSubmission) Submission {
	s := Submission{
		ID: SubmissionID(row.ID), AnswerID: row.AnswerID, QuestionID: library.QuestionID(row.QuestionID),
		LanguageID: library.LanguageID(row.LanguageID), Kind: Kind(row.Kind), Source: row.Source,
		Status: Status(row.Status), Score: row.Score, MaxScore: row.MaxScore, Revision: int(row.Revision),
		GradedAt: row.GradedAt, CreatedAt: row.CreatedAt, Cases: []CaseResult{},
	}
	if row.CustomStdin.Valid {
		v := row.CustomStdin.String
		s.CustomStdin = &v
	}
	if row.Error.Valid {
		v := row.Error.String
		s.Error = &v
	}
	if row.BatchID.Valid {
		s.batchID = row.BatchID.String
	}
	return s
}

func text(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.Wrap(err, apperr.CodeNotFound, "submission not found")
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23503", "23514": // foreign_key_violation, check_violation
			return apperr.Wrap(err, apperr.CodeValidation, "submission is invalid")
		}
	}
	return err
}
