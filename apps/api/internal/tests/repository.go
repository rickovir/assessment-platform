package tests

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

// Repository is M4's data access. Every method takes the company from
// identity.CompanyFromContext, except InvitationByTokenHash, which serves a
// candidate who has no company until their token names one. It decides
// nothing.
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

// ---------- tests ----------

func (r *Repository) CreateTest(ctx context.Context, t Test, createdBy *identity.UserID) (Test, error) {
	cid, err := company(ctx)
	if err != nil {
		return Test{}, err
	}
	p := sqlc.CreateTestParams{
		CompanyID: cid, Name: t.Name, Intro: t.Intro, DeadlineAt: t.DeadlineAt, Sequential: t.Sequential,
	}
	if createdBy != nil {
		p.CreatedBy = uuid.NullUUID{UUID: createdBy.UUID(), Valid: true}
	}
	row, err := r.q.CreateTest(ctx, p)
	if err != nil {
		return Test{}, mapErr(err, "test")
	}
	return toTest(row), nil
}

// GetTest returns a test of the context's company. forUpdate locks the row
// until the transaction ends. Status is left for the service to compute.
func (r *Repository) GetTest(ctx context.Context, id TestID, forUpdate bool) (Test, error) {
	cid, err := company(ctx)
	if err != nil {
		return Test{}, err
	}
	var row sqlc.Test
	if forUpdate {
		row, err = r.q.GetTestForUpdate(ctx, sqlc.GetTestForUpdateParams{CompanyID: cid, ID: id.UUID()})
	} else {
		row, err = r.q.GetTest(ctx, sqlc.GetTestParams{CompanyID: cid, ID: id.UUID()})
	}
	if err != nil {
		return Test{}, mapErr(err, "test")
	}
	return toTest(row), nil
}

// listFilter is TestList with the clock the status filter compares against.
type listFilter struct {
	TestList
	Now time.Time
}

func (r *Repository) ListTests(ctx context.Context, f listFilter) ([]Test, error) {
	cid, err := company(ctx)
	if err != nil {
		return nil, err
	}
	p := sqlc.ListTestsParams{
		CompanyID: cid, Now: f.Now, RowLimit: int32(f.Limit), //nolint:gosec // capped by the service
		Status: pgtype.Text{String: string(f.Status), Valid: f.Status != ""},
	}
	if f.Cursor != nil {
		p.Cursor = uuid.NullUUID{UUID: f.Cursor.UUID(), Valid: true}
	}
	rows, err := r.q.ListTests(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]Test, len(rows))
	for i, row := range rows {
		t := toTest(sqlc.Test{
			ID: row.ID, CompanyID: row.CompanyID, Name: row.Name, Intro: row.Intro, DeadlineAt: row.DeadlineAt,
			Sequential: row.Sequential, Status: row.Status, PublishedAt: row.PublishedAt, CreatedBy: row.CreatedBy,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		})
		t.ModuleCount = int(row.ModuleCount)
		t.InvitationCount = int(row.InvitationCount)
		out[i] = t
	}
	return out, nil
}

func (r *Repository) UpdateTest(ctx context.Context, t Test) (Test, error) {
	cid, err := company(ctx)
	if err != nil {
		return Test{}, err
	}
	row, err := r.q.UpdateTest(ctx, sqlc.UpdateTestParams{
		CompanyID: cid, ID: t.ID.UUID(), Name: t.Name, Intro: t.Intro, DeadlineAt: t.DeadlineAt, Sequential: t.Sequential,
	})
	if err != nil {
		return Test{}, mapErr(err, "test")
	}
	return toTest(row), nil
}

// PublishTest marks a draft open. It returns not_found when the test is
// not a draft (any more).
func (r *Repository) PublishTest(ctx context.Context, id TestID) (Test, error) {
	cid, err := company(ctx)
	if err != nil {
		return Test{}, err
	}
	row, err := r.q.PublishTest(ctx, sqlc.PublishTestParams{CompanyID: cid, ID: id.UUID()})
	if err != nil {
		return Test{}, mapErr(err, "draft test")
	}
	return toTest(row), nil
}

// DeleteDraftTest deletes a draft and reports whether one was deleted.
func (r *Repository) DeleteDraftTest(ctx context.Context, id TestID) (bool, error) {
	cid, err := company(ctx)
	if err != nil {
		return false, err
	}
	n, err := r.q.DeleteDraftTest(ctx, sqlc.DeleteDraftTestParams{CompanyID: cid, ID: id.UUID()})
	return n > 0, err
}

// ---------- test modules ----------

func (r *Repository) ListTestModules(ctx context.Context, id TestID) ([]TestModule, error) {
	cid, err := company(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := r.q.ListTestModules(ctx, sqlc.ListTestModulesParams{CompanyID: cid, TestID: id.UUID()})
	if err != nil {
		return nil, err
	}
	out := make([]TestModule, len(rows))
	for i, row := range rows {
		out[i] = toTestModule(row)
	}
	return out, nil
}

// ReplaceTestModules deletes a test's modules and inserts ms in order.
func (r *Repository) ReplaceTestModules(ctx context.Context, id TestID, ms []TestModule) error {
	cid, err := company(ctx)
	if err != nil {
		return err
	}
	if err := r.q.DeleteTestModules(ctx, sqlc.DeleteTestModulesParams{CompanyID: cid, TestID: id.UUID()}); err != nil {
		return err
	}
	for i, m := range ms {
		langs := make([]int32, len(m.AllowedLanguageIDs))
		for j, l := range m.AllowedLanguageIDs {
			langs[j] = int32(l)
		}
		_, err := r.q.InsertTestModule(ctx, sqlc.InsertTestModuleParams{
			CompanyID: cid, TestID: id.UUID(), ModuleID: m.ModuleID.UUID(), Position: int32(i), //nolint:gosec // at most MaxModules
			TimeLimitSec: int32(m.TimeLimitSec), PassingGrade: m.PassingGrade, AllowedLanguageIds: langs, //nolint:gosec // validated range
		})
		if err != nil {
			return mapErr(err, "test module")
		}
	}
	return nil
}

// ---------- candidates and invitations ----------

// UpsertCandidate returns the company's candidate with email, creating it.
func (r *Repository) UpsertCandidate(ctx context.Context, email, name string) (Candidate, error) {
	cid, err := company(ctx)
	if err != nil {
		return Candidate{}, err
	}
	row, err := r.q.UpsertCandidate(ctx, sqlc.UpsertCandidateParams{CompanyID: cid, Email: email, Name: name})
	if err != nil {
		return Candidate{}, mapErr(err, "candidate")
	}
	return Candidate{ID: row.ID, Email: row.Email, Name: row.Name}, nil
}

// CreateInvitation invites a candidate. ok is false when they already are.
func (r *Repository) CreateInvitation(ctx context.Context, testID TestID, c Candidate, tokenHash, tokenSalt []byte) (inv Invitation, ok bool, err error) {
	cid, err := company(ctx)
	if err != nil {
		return Invitation{}, false, err
	}
	row, err := r.q.CreateInvitation(ctx, sqlc.CreateInvitationParams{
		CompanyID: cid, TestID: testID.UUID(), CandidateID: c.ID, TokenHash: tokenHash, TokenSalt: tokenSalt,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Invitation{}, false, nil
	}
	if err != nil {
		return Invitation{}, false, mapErr(err, "invitation")
	}
	return toInvitation(row, c.Email, c.Name), true, nil
}

func (r *Repository) GetInvitation(ctx context.Context, id InvitationID) (Invitation, error) {
	cid, err := company(ctx)
	if err != nil {
		return Invitation{}, err
	}
	row, err := r.q.GetInvitation(ctx, sqlc.GetInvitationParams{CompanyID: cid, ID: id.UUID()})
	if err != nil {
		return Invitation{}, mapErr(err, "invitation")
	}
	return toInvitation(row.Invitation, row.Email, row.CandidateName), nil
}

func (r *Repository) ListInvitations(ctx context.Context, testID TestID, f InvitationList) ([]Invitation, error) {
	cid, err := company(ctx)
	if err != nil {
		return nil, err
	}
	p := sqlc.ListInvitationsParams{
		CompanyID: cid, TestID: testID.UUID(), RowLimit: int32(f.Limit), //nolint:gosec // capped by the service
		Status: pgtype.Text{String: string(f.Status), Valid: f.Status != ""},
	}
	if f.Cursor != nil {
		p.Cursor = uuid.NullUUID{UUID: f.Cursor.UUID(), Valid: true}
	}
	rows, err := r.q.ListInvitations(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]Invitation, len(rows))
	for i, row := range rows {
		out[i] = toInvitation(row.Invitation, row.Email, row.CandidateName)
	}
	return out, nil
}

// CountInvitations returns a test's invitations by status; every status is present.
func (r *Repository) CountInvitations(ctx context.Context, testID TestID) (map[InvitationStatus]int, error) {
	cid, err := company(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := r.q.CountInvitationsByStatus(ctx, sqlc.CountInvitationsByStatusParams{CompanyID: cid, TestID: testID.UUID()})
	if err != nil {
		return nil, err
	}
	out := map[InvitationStatus]int{
		InvitationPending: 0, InvitationSent: 0, InvitationStarted: 0, InvitationCompleted: 0,
	}
	for _, row := range rows {
		out[InvitationStatus(row.Status)] = int(row.N)
	}
	return out, nil
}

func (r *Repository) MarkInvitationSent(ctx context.Context, id InvitationID) error {
	cid, err := company(ctx)
	if err != nil {
		return err
	}
	_, err = r.q.MarkInvitationSent(ctx, sqlc.MarkInvitationSentParams{CompanyID: cid, ID: id.UUID()})
	return mapErr(err, "invitation")
}

func (r *Repository) SetInvitationError(ctx context.Context, id InvitationID, msg string) error {
	cid, err := company(ctx)
	if err != nil {
		return err
	}
	return r.q.SetInvitationError(ctx, sqlc.SetInvitationErrorParams{
		CompanyID: cid, ID: id.UUID(), LastError: pgtype.Text{String: msg, Valid: true},
	})
}

func (r *Repository) SetInvitationToken(ctx context.Context, id InvitationID, tokenHash, tokenSalt []byte) error {
	cid, err := company(ctx)
	if err != nil {
		return err
	}
	return r.q.SetInvitationToken(ctx, sqlc.SetInvitationTokenParams{
		CompanyID: cid, ID: id.UUID(), TokenHash: tokenHash, TokenSalt: tokenSalt,
	})
}

// MarkInvitationStarted moves a pending or sent invitation to started and
// reports whether it changed.
func (r *Repository) MarkInvitationStarted(ctx context.Context, id InvitationID) (bool, error) {
	cid, err := company(ctx)
	if err != nil {
		return false, err
	}
	n, err := r.q.MarkInvitationStarted(ctx, sqlc.MarkInvitationStartedParams{CompanyID: cid, ID: id.UUID()})
	return n > 0, err
}

// MarkInvitationCompleted moves an invitation that is not completed to
// completed and reports whether it changed.
func (r *Repository) MarkInvitationCompleted(ctx context.Context, id InvitationID) (bool, error) {
	cid, err := company(ctx)
	if err != nil {
		return false, err
	}
	n, err := r.q.MarkInvitationCompleted(ctx, sqlc.MarkInvitationCompletedParams{CompanyID: cid, ID: id.UUID()})
	return n > 0, err
}

// tokenLookup is an invitation found by its token, with its test.
type tokenLookup struct {
	Invitation ResolvedInvitation
	TestStatus string // stored: draft or open
}

// InvitationByTokenHash finds an invitation by its token's hash, in any
// company. It is the one unscoped read.
func (r *Repository) InvitationByTokenHash(ctx context.Context, hash []byte) (tokenLookup, error) {
	row, err := r.q.GetInvitationByTokenHash(ctx, hash)
	if err != nil {
		return tokenLookup{}, mapErr(err, "invitation")
	}
	i := row.Invitation
	return tokenLookup{
		Invitation: ResolvedInvitation{
			ID: InvitationID(i.ID), CompanyID: identity.CompanyID(i.CompanyID), TestID: TestID(i.TestID),
			CandidateID: i.CandidateID, CandidateEmail: row.Email, CandidateName: row.CandidateName,
			Status: InvitationStatus(i.Status), TestName: row.TestName, DeadlineAt: row.DeadlineAt,
		},
		TestStatus: row.TestStatus,
	}, nil
}

// ---------- mapping ----------

func toTest(row sqlc.Test) Test {
	return Test{
		ID: TestID(row.ID), Name: row.Name, Intro: row.Intro, DeadlineAt: row.DeadlineAt, Sequential: row.Sequential,
		PublishedAt: row.PublishedAt, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, stored: row.Status,
	}
}

func toTestModule(row sqlc.TestModule) TestModule {
	langs := make([]library.LanguageID, len(row.AllowedLanguageIds))
	for i, l := range row.AllowedLanguageIds {
		langs[i] = library.LanguageID(l)
	}
	return TestModule{
		ID: TestModuleID(row.ID), ModuleID: library.ModuleID(row.ModuleID), Position: int(row.Position),
		TimeLimitSec: int(row.TimeLimitSec), PassingGrade: row.PassingGrade, AllowedLanguageIDs: langs,
	}
}

func toInvitation(row sqlc.Invitation, email, name string) Invitation {
	inv := Invitation{
		ID: InvitationID(row.ID), TestID: TestID(row.TestID),
		Candidate: Candidate{ID: row.CandidateID, Email: email, Name: name},
		Status:    InvitationStatus(row.Status), SentAt: row.SentAt, SendCount: int(row.SendCount),
		StartedAt: row.StartedAt, CompletedAt: row.CompletedAt, CreatedAt: row.CreatedAt,
		tokenHash: row.TokenHash, tokenSalt: row.TokenSalt,
	}
	if row.LastError.Valid {
		msg := row.LastError.String
		inv.LastError = &msg
	}
	return inv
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
