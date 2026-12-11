package library

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/assessment-platform/api/db/sqlc"
	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/platform"
	"github.com/assessment-platform/api/internal/platform/apperr"
)

// Repository is M3's data access. Every method that reads or writes a
// company-owned row takes the company from identity.CompanyFromContext, so
// none can run unscoped. It decides nothing.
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

// ---------- languages ----------

func (r *Repository) ListLanguages(ctx context.Context, enabledOnly bool) ([]Language, error) {
	rows, err := r.q.ListLanguages(ctx, enabledOnly)
	if err != nil {
		return nil, err
	}
	out := make([]Language, len(rows))
	for i, l := range rows {
		out[i] = Language{
			ID: LanguageID(l.ID), Slug: l.Slug, DisplayName: l.DisplayName,
			Judge0ID: int(l.Judge0ID), MonacoMode: l.MonacoMode, Enabled: l.Enabled,
		}
	}
	return out, nil
}

func (r *Repository) GetLanguage(ctx context.Context, id LanguageID) (Language, error) {
	l, err := r.q.GetLanguage(ctx, int32(id))
	if err != nil {
		return Language{}, mapErr(err, "language")
	}
	return Language{
		ID: LanguageID(l.ID), Slug: l.Slug, DisplayName: l.DisplayName,
		Judge0ID: int(l.Judge0ID), MonacoMode: l.MonacoMode, Enabled: l.Enabled,
	}, nil
}

// ---------- modules ----------

// NewModule is what CreateModule stores.
type NewModule struct {
	Type         ModuleType
	Name         string
	Complexity   Complexity
	TotalTimeSec int
	Tags         []string
	Intro        string
	Settings     ModuleSettings
	CopiedFrom   *ModuleID
	CreatedBy    *identity.UserID
}

func (r *Repository) CreateModule(ctx context.Context, m NewModule) (Module, error) {
	cid, err := company(ctx)
	if err != nil {
		return Module{}, err
	}
	settings, err := json.Marshal(m.Settings)
	if err != nil {
		return Module{}, err
	}
	p := sqlc.CreateModuleParams{
		CompanyID: cid, Type: string(m.Type), Name: m.Name, Complexity: string(m.Complexity),
		TotalTimeSec: int32(m.TotalTimeSec), Tags: m.Tags, Intro: m.Intro, Settings: settings, //nolint:gosec // validated range
	}
	if m.CopiedFrom != nil {
		p.CopiedFrom = uuid.NullUUID{UUID: m.CopiedFrom.UUID(), Valid: true}
	}
	if m.CreatedBy != nil {
		p.CreatedBy = uuid.NullUUID{UUID: m.CreatedBy.UUID(), Valid: true}
	}
	row, err := r.q.CreateModule(ctx, p)
	if err != nil {
		return Module{}, mapErr(err, "module")
	}
	return toModule(row, 0)
}

// GetModule returns a module of the context's company. forUpdate locks the
// row until the transaction ends.
func (r *Repository) GetModule(ctx context.Context, id ModuleID, forUpdate bool) (Module, error) {
	cid, err := company(ctx)
	if err != nil {
		return Module{}, err
	}
	var row sqlc.Module
	if forUpdate {
		row, err = r.q.GetModuleForUpdate(ctx, sqlc.GetModuleForUpdateParams{CompanyID: cid, ID: id.UUID()})
	} else {
		row, err = r.q.GetModule(ctx, sqlc.GetModuleParams{CompanyID: cid, ID: id.UUID()})
	}
	if err != nil {
		return Module{}, mapErr(err, "module")
	}
	return toModule(row, 0)
}

// CountQuestions returns how many questions a module has.
func (r *Repository) CountQuestions(ctx context.Context, id ModuleID) (int, error) {
	cid, err := company(ctx)
	if err != nil {
		return 0, err
	}
	n, err := r.q.CountQuestions(ctx, sqlc.CountQuestionsParams{CompanyID: cid, ModuleID: id.UUID()})
	return int(n), err
}

func (r *Repository) ListModules(ctx context.Context, f ModuleList) ([]Module, error) {
	cid, err := company(ctx)
	if err != nil {
		return nil, err
	}
	p := sqlc.ListModulesParams{
		CompanyID: cid, IncludeArchived: f.IncludeArchived, RowLimit: int32(f.Limit), //nolint:gosec // capped by the service
		Type:  pgtype.Text{String: string(f.Type), Valid: f.Type != ""},
		Tag:   pgtype.Text{String: f.Tag, Valid: f.Tag != ""},
		Query: pgtype.Text{String: f.Query, Valid: f.Query != ""},
	}
	if f.Cursor != nil {
		p.Cursor = uuid.NullUUID{UUID: f.Cursor.UUID(), Valid: true}
	}
	rows, err := r.q.ListModules(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]Module, 0, len(rows))
	for _, row := range rows {
		m, err := toModule(sqlc.Module{
			ID: row.ID, CompanyID: row.CompanyID, Type: row.Type, Name: row.Name, Complexity: row.Complexity,
			TotalTimeSec: row.TotalTimeSec, Tags: row.Tags, Intro: row.Intro, Settings: row.Settings,
			CopiedFrom: row.CopiedFrom, CreatedBy: row.CreatedBy, LockedAt: row.LockedAt,
			ArchivedAt: row.ArchivedAt, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		}, int(row.QuestionCount))
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func (r *Repository) UpdateModule(ctx context.Context, m Module) (Module, error) {
	cid, err := company(ctx)
	if err != nil {
		return Module{}, err
	}
	settings, err := json.Marshal(m.Settings)
	if err != nil {
		return Module{}, err
	}
	row, err := r.q.UpdateModule(ctx, sqlc.UpdateModuleParams{
		CompanyID: cid, ID: m.ID.UUID(), Name: m.Name, Complexity: string(m.Complexity),
		TotalTimeSec: int32(m.TotalTimeSec), Tags: m.Tags, Intro: m.Intro, Settings: settings, //nolint:gosec // validated range
	})
	if err != nil {
		return Module{}, mapErr(err, "module")
	}
	return toModule(row, m.QuestionCount)
}

func (r *Repository) ArchiveModule(ctx context.Context, id ModuleID) (Module, error) {
	cid, err := company(ctx)
	if err != nil {
		return Module{}, err
	}
	row, err := r.q.ArchiveModule(ctx, sqlc.ArchiveModuleParams{CompanyID: cid, ID: id.UUID()})
	if err != nil {
		return Module{}, mapErr(err, "module")
	}
	return toModule(row, 0)
}

func (r *Repository) LockModule(ctx context.Context, id ModuleID) (Module, error) {
	cid, err := company(ctx)
	if err != nil {
		return Module{}, err
	}
	row, err := r.q.LockModule(ctx, sqlc.LockModuleParams{CompanyID: cid, ID: id.UUID()})
	if err != nil {
		return Module{}, mapErr(err, "module")
	}
	return toModule(row, 0)
}

func toModule(row sqlc.Module, questionCount int) (Module, error) {
	m := Module{
		ID: ModuleID(row.ID), Type: ModuleType(row.Type), Name: row.Name, Complexity: Complexity(row.Complexity),
		TotalTimeSec: int(row.TotalTimeSec), Tags: row.Tags, Intro: row.Intro, Settings: DefaultSettings(),
		LockedAt: row.LockedAt, ArchivedAt: row.ArchivedAt, QuestionCount: questionCount,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if m.Tags == nil {
		m.Tags = []string{}
	}
	if row.CopiedFrom.Valid {
		id := ModuleID(row.CopiedFrom.UUID)
		m.CopiedFrom = &id
	}
	if len(row.Settings) > 0 {
		if err := json.Unmarshal(row.Settings, &m.Settings); err != nil {
			return Module{}, fmt.Errorf("module %s settings: %w", row.ID, err)
		}
	}
	return m, nil
}

// ---------- questions ----------

// GetQuestion returns a question of the context's company with its options
// and test cases. Type is left empty: the caller knows the module.
func (r *Repository) GetQuestion(ctx context.Context, id QuestionID) (Question, error) {
	cid, err := company(ctx)
	if err != nil {
		return Question{}, err
	}
	row, err := r.q.GetQuestion(ctx, sqlc.GetQuestionParams{CompanyID: cid, ID: id.UUID()})
	if err != nil {
		return Question{}, mapErr(err, "question")
	}
	qs, err := r.withChildren(ctx, cid, []sqlc.Question{row})
	if err != nil {
		return Question{}, err
	}
	return qs[0], nil
}

// ListQuestions returns a module's questions in order, with options and test cases.
func (r *Repository) ListQuestions(ctx context.Context, moduleID ModuleID) ([]Question, error) {
	cid, err := company(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := r.q.ListQuestions(ctx, sqlc.ListQuestionsParams{CompanyID: cid, ModuleID: moduleID.UUID()})
	if err != nil {
		return nil, err
	}
	return r.withChildren(ctx, cid, rows)
}

func (r *Repository) withChildren(ctx context.Context, cid uuid.UUID, rows []sqlc.Question) ([]Question, error) {
	ids := make([]uuid.UUID, len(rows))
	out := make([]Question, len(rows))
	byID := make(map[uuid.UUID]*Question, len(rows))
	for i, row := range rows {
		q, err := toQuestion(row)
		if err != nil {
			return nil, err
		}
		out[i] = q
		ids[i] = row.ID
		byID[row.ID] = &out[i]
	}
	if len(rows) == 0 {
		return out, nil
	}
	opts, err := r.q.ListOptions(ctx, sqlc.ListOptionsParams{CompanyID: cid, QuestionIds: ids})
	if err != nil {
		return nil, err
	}
	for _, o := range opts {
		q := byID[o.QuestionID]
		q.Options = append(q.Options, Option{ID: o.ID, Label: o.Label, Body: o.Body, IsCorrect: o.IsCorrect})
	}
	cases, err := r.q.ListTestCases(ctx, sqlc.ListTestCasesParams{CompanyID: cid, QuestionIds: ids})
	if err != nil {
		return nil, err
	}
	for _, c := range cases {
		q := byID[c.QuestionID]
		q.TestCases = append(q.TestCases, TestCase{
			ID: c.ID, Position: int(c.Position), Stdin: c.Stdin, ExpectedOutput: c.ExpectedOutput,
			Weight: c.Weight, IsSample: c.IsSample,
		})
	}
	return out, nil
}

// QuestionRow is the stored part of a question, without options and cases.
type QuestionRow struct {
	ModuleID            ModuleID
	Body                string
	ImageURL            *string
	MaxScore            float64
	Explanation         string
	StarterCode         map[string]string
	ReferenceSource     string
	ReferenceLanguageID *LanguageID
	CompareMode         CompareMode
	CPUTimeMs           *int
	MemoryKB            *int
	Revision            int
	Verification        Verification
}

// RowOf returns the stored fields of q.
func RowOf(q Question) QuestionRow {
	return QuestionRow{
		ModuleID: q.ModuleID, Body: q.Body, ImageURL: q.ImageURL, MaxScore: q.MaxScore, Explanation: q.Explanation,
		StarterCode: q.StarterCode, ReferenceSource: q.ReferenceSource, ReferenceLanguageID: q.ReferenceLanguageID,
		CompareMode: q.CompareMode, CPUTimeMs: q.CPUTimeMs, MemoryKB: q.MemoryKB, Revision: q.Revision,
		Verification: q.Verification,
	}
}

// CreateQuestion appends a question to its module.
func (r *Repository) CreateQuestion(ctx context.Context, in QuestionRow) (Question, error) {
	cid, err := company(ctx)
	if err != nil {
		return Question{}, err
	}
	f, err := encodeRow(in)
	if err != nil {
		return Question{}, err
	}
	row, err := r.q.CreateQuestion(ctx, sqlc.CreateQuestionParams{
		CompanyID: cid, ModuleID: in.ModuleID.UUID(), Body: in.Body, ImageUrl: f.image, MaxScore: in.MaxScore,
		Explanation: in.Explanation, Config: f.config, ReferenceSource: in.ReferenceSource,
		ReferenceLanguageID: f.lang, CompareMode: string(in.CompareMode), CpuTimeMs: f.cpu, MemoryKb: f.mem,
		VerifyStatus: string(in.Verification.Status), VerifyResult: f.result, VerifiedAt: in.Verification.VerifiedAt,
	})
	if err != nil {
		return Question{}, mapErr(err, "question")
	}
	return toQuestion(row)
}

// UpdateQuestion writes every stored field of question id.
func (r *Repository) UpdateQuestion(ctx context.Context, id QuestionID, in QuestionRow) (Question, error) {
	cid, err := company(ctx)
	if err != nil {
		return Question{}, err
	}
	f, err := encodeRow(in)
	if err != nil {
		return Question{}, err
	}
	row, err := r.q.UpdateQuestion(ctx, sqlc.UpdateQuestionParams{
		CompanyID: cid, ID: id.UUID(), Body: in.Body, ImageUrl: f.image, MaxScore: in.MaxScore,
		Explanation: in.Explanation, Config: f.config, ReferenceSource: in.ReferenceSource,
		ReferenceLanguageID: f.lang, CompareMode: string(in.CompareMode), CpuTimeMs: f.cpu, MemoryKb: f.mem,
		Revision: int32(in.Revision), VerifyStatus: string(in.Verification.Status), //nolint:gosec // small counter
		VerifyResult: f.result, VerifiedAt: in.Verification.VerifiedAt,
	})
	if err != nil {
		return Question{}, mapErr(err, "question")
	}
	return toQuestion(row)
}

func (r *Repository) DeleteQuestion(ctx context.Context, id QuestionID) error {
	cid, err := company(ctx)
	if err != nil {
		return err
	}
	n, err := r.q.DeleteQuestion(ctx, sqlc.DeleteQuestionParams{CompanyID: cid, ID: id.UUID()})
	if err != nil {
		return err
	}
	if n == 0 {
		return apperr.New(apperr.CodeNotFound, "question not found")
	}
	return nil
}

// SetVerifyPending marks a question's verification as running.
func (r *Repository) SetVerifyPending(ctx context.Context, id QuestionID) (Question, error) {
	cid, err := company(ctx)
	if err != nil {
		return Question{}, err
	}
	row, err := r.q.SetVerifyPending(ctx, sqlc.SetVerifyPendingParams{CompanyID: cid, ID: id.UUID()})
	if err != nil {
		return Question{}, mapErr(err, "question")
	}
	return toQuestion(row)
}

// SetVerifyResult stores a verify outcome if the question is still at
// revision and pending. It reports whether it stored it.
func (r *Repository) SetVerifyResult(ctx context.Context, id QuestionID, revision int, v Verification) (bool, error) {
	cid, err := company(ctx)
	if err != nil {
		return false, err
	}
	result, err := json.Marshal(verifyResult{Message: v.Message, Cases: v.Cases})
	if err != nil {
		return false, err
	}
	n, err := r.q.SetVerifyResult(ctx, sqlc.SetVerifyResultParams{
		CompanyID: cid, ID: id.UUID(), Revision: int32(revision), //nolint:gosec // small counter
		VerifyStatus: string(v.Status), VerifyResult: result, VerifiedAt: v.VerifiedAt,
	})
	return n > 0, err
}

// ReplaceOptions replaces a question's options. The caller has loaded the
// question through the company scope first.
func (r *Repository) ReplaceOptions(ctx context.Context, id QuestionID, opts []OptionInput) error {
	if err := r.q.DeleteOptions(ctx, id.UUID()); err != nil {
		return err
	}
	for i, o := range opts {
		if err := r.q.InsertOption(ctx, sqlc.InsertOptionParams{
			QuestionID: id.UUID(), Label: OptionLabel(i), Body: o.Body, IsCorrect: o.IsCorrect,
		}); err != nil {
			return mapErr(err, "option")
		}
	}
	return nil
}

// ReplaceTestCases replaces a question's test cases. The caller has loaded
// the question through the company scope first.
func (r *Repository) ReplaceTestCases(ctx context.Context, id QuestionID, cases []TestCaseInput) error {
	if err := r.q.DeleteTestCases(ctx, id.UUID()); err != nil {
		return err
	}
	for i, c := range cases {
		if err := r.q.InsertTestCase(ctx, sqlc.InsertTestCaseParams{
			QuestionID: id.UUID(), Position: int32(i), Stdin: c.Stdin, ExpectedOutput: c.ExpectedOutput, //nolint:gosec // at most 20
			Weight: c.Weight, IsSample: c.IsSample,
		}); err != nil {
			return mapErr(err, "test case")
		}
	}
	return nil
}

// OptionLabel is the label of the i-th option: A, B, C, D, E.
func OptionLabel(i int) string { return string(rune('A' + i)) }

type encodedRow struct {
	image    pgtype.Text
	lang     pgtype.Int4
	cpu, mem pgtype.Int4
	config   []byte
	result   []byte
}

func encodeRow(in QuestionRow) (encodedRow, error) {
	var f encodedRow
	var err error
	if f.config, err = json.Marshal(questionConfig{StarterCode: in.StarterCode}); err != nil {
		return f, err
	}
	if in.Verification.Status != VerifyUnverified && in.Verification.Status != VerifyPending {
		if f.result, err = json.Marshal(verifyResult{Message: in.Verification.Message, Cases: in.Verification.Cases}); err != nil {
			return f, err
		}
	}
	if in.ImageURL != nil {
		f.image = pgtype.Text{String: *in.ImageURL, Valid: true}
	}
	if in.ReferenceLanguageID != nil {
		f.lang = pgtype.Int4{Int32: int32(*in.ReferenceLanguageID), Valid: true}
	}
	if in.CPUTimeMs != nil {
		f.cpu = pgtype.Int4{Int32: int32(*in.CPUTimeMs), Valid: true} //nolint:gosec // validated range
	}
	if in.MemoryKB != nil {
		f.mem = pgtype.Int4{Int32: int32(*in.MemoryKB), Valid: true} //nolint:gosec // validated range
	}
	return f, nil
}

func toQuestion(row sqlc.Question) (Question, error) {
	q := Question{
		ID: QuestionID(row.ID), ModuleID: ModuleID(row.ModuleID), Position: int(row.Position), Body: row.Body,
		MaxScore: row.MaxScore, Explanation: row.Explanation, ReferenceSource: row.ReferenceSource,
		CompareMode: CompareMode(row.CompareMode), Revision: int(row.Revision),
		Options: []Option{}, TestCases: []TestCase{}, StarterCode: map[string]string{},
		Verification: Verification{Status: VerifyStatus(row.VerifyStatus), VerifiedAt: row.VerifiedAt, Cases: []VerifyCase{}},
		CreatedAt:    row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if row.ImageUrl.Valid {
		q.ImageURL = &row.ImageUrl.String
	}
	if row.ReferenceLanguageID.Valid {
		id := LanguageID(row.ReferenceLanguageID.Int32)
		q.ReferenceLanguageID = &id
	}
	if row.CpuTimeMs.Valid {
		v := int(row.CpuTimeMs.Int32)
		q.CPUTimeMs = &v
	}
	if row.MemoryKb.Valid {
		v := int(row.MemoryKb.Int32)
		q.MemoryKB = &v
	}
	if len(row.Config) > 0 {
		var cfg questionConfig
		if err := json.Unmarshal(row.Config, &cfg); err != nil {
			return Question{}, fmt.Errorf("question %s config: %w", row.ID, err)
		}
		if cfg.StarterCode != nil {
			q.StarterCode = cfg.StarterCode
		}
	}
	if len(row.VerifyResult) > 0 {
		var res verifyResult
		if err := json.Unmarshal(row.VerifyResult, &res); err != nil {
			return Question{}, fmt.Errorf("question %s verify result: %w", row.ID, err)
		}
		q.Verification.Message = res.Message
		if res.Cases != nil {
			q.Verification.Cases = res.Cases
		}
	}
	return q, nil
}

// mapErr turns "no rows" into not_found, unique violations into conflict and
// check or foreign-key violations into validation errors.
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
