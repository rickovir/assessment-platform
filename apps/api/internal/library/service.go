package library

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/assessment-platform/api/internal/execution"
	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/platform/apperr"
)

// Limits on what a recruiter may enter.
const (
	MaxOptions      = 5
	MinOptions      = 2
	MaxTestCases    = execution.MaxCases // one Judge0 batch per run
	MaxTags         = 20
	MaxTagLen       = 50
	MaxNameLen      = 200
	MaxBodyLen      = 50000
	MaxIntroLen     = 20000
	MaxOptionLen    = 5000
	MaxSourceLen    = execution.MaxSourceBytes
	MaxCaseIOLen    = 256 * 1024
	MinCPUTimeMs    = 100
	MaxCPUTimeMs    = int(execution.MaxCPUTime / time.Millisecond)
	MinMemoryKB     = 2048
	MaxMemoryKB     = execution.MaxMemoryKB
	MaxPoints       = 1000
	DefaultPageSize = 50
	MaxPageSize     = 100
)

// Enqueuer inserts a River job in a transaction (platform.Jobs).
type Enqueuer interface {
	InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Service holds M3's business rules. It never reads *gin.Context.
type Service struct {
	repo *Repository
	jobs Enqueuer // nil: Verify is unavailable
	now  func() time.Time
}

// NewService builds the service. jobs may be nil in tests that never verify.
func NewService(repo *Repository, jobs Enqueuer) *Service {
	return &Service{repo: repo, jobs: jobs, now: time.Now}
}

var (
	errLocked   = apperr.New(apperr.CodeConflict, "module is used by a published test; copy it to make changes")
	errArchived = apperr.New(apperr.CodeConflict, "module is archived")
)

// ---------- languages ----------

// Languages returns the enabled programming languages.
func (s *Service) Languages(ctx context.Context) ([]Language, error) {
	return s.repo.ListLanguages(ctx, true)
}

// Language returns a language by ID, enabled or not (LanguageReader).
func (s *Service) Language(ctx context.Context, id LanguageID) (Language, error) {
	return s.repo.GetLanguage(ctx, id)
}

func (s *Service) languageSlugs(ctx context.Context) (map[string]Language, map[LanguageID]Language, error) {
	langs, err := s.repo.ListLanguages(ctx, true)
	if err != nil {
		return nil, nil, err
	}
	bySlug := make(map[string]Language, len(langs))
	byID := make(map[LanguageID]Language, len(langs))
	for _, l := range langs {
		bySlug[l.Slug] = l
		byID[l.ID] = l
	}
	return bySlug, byID, nil
}

// ---------- modules ----------

// ListModules returns one page of the company's modules, newest first.
func (s *Service) ListModules(ctx context.Context, f ModuleList) (ModulePage, error) {
	if f.Type != "" && !f.Type.Valid() {
		return ModulePage{}, apperr.Validation(map[string]string{"type": "must be one of: mcq programming"})
	}
	if f.Limit <= 0 {
		f.Limit = DefaultPageSize
	}
	f.Limit = min(f.Limit, MaxPageSize)
	f.Query = strings.TrimSpace(f.Query)
	want := f.Limit
	f.Limit++ // one extra row tells whether there is a next page
	items, err := s.repo.ListModules(ctx, f)
	if err != nil {
		return ModulePage{}, err
	}
	page := ModulePage{Items: items}
	if len(items) > want {
		page.Items = items[:want]
		next := page.Items[want-1].ID
		page.NextCursor = &next
	}
	return page, nil
}

// CreateModule creates an empty module.
func (s *Service) CreateModule(ctx context.Context, in CreateModule) (Module, error) {
	fields := map[string]string{}
	if !in.Type.Valid() {
		fields["type"] = "must be one of: mcq programming"
	}
	if in.Complexity == "" {
		in.Complexity = ComplexityEasy
	}
	if in.TotalTimeSec == 0 {
		in.TotalTimeSec = 1800
	}
	settings := DefaultSettings()
	if in.Settings != nil {
		settings = *in.Settings
	}
	m := Module{
		Type: in.Type, Name: strings.TrimSpace(in.Name), Complexity: in.Complexity,
		TotalTimeSec: in.TotalTimeSec, Tags: normalizeTags(in.Tags), Intro: in.Intro, Settings: settings,
	}
	validateModule(m, fields)
	if len(fields) > 0 {
		return Module{}, apperr.Validation(fields)
	}
	nm := NewModule{
		Type: m.Type, Name: m.Name, Complexity: m.Complexity, TotalTimeSec: m.TotalTimeSec,
		Tags: m.Tags, Intro: m.Intro, Settings: m.Settings,
	}
	if p, err := identity.PrincipalFromContext(ctx); err == nil {
		nm.CreatedBy = &p.UserID
	}
	return s.repo.CreateModule(ctx, nm)
}

// GetModule returns a module of the context's company.
func (s *Service) GetModule(ctx context.Context, id ModuleID) (Module, error) {
	m, err := s.repo.GetModule(ctx, id, false)
	if err != nil {
		return Module{}, err
	}
	m.QuestionCount, err = s.repo.CountQuestions(ctx, id)
	return m, err
}

// UpdateModule changes a module's settings. Locked modules refuse.
func (s *Service) UpdateModule(ctx context.Context, id ModuleID, in UpdateModule) (Module, error) {
	var out Module
	err := s.repo.InTx(ctx, func(r *Repository) error {
		m, err := editable(ctx, r, id)
		if err != nil {
			return err
		}
		if in.Name != nil {
			m.Name = strings.TrimSpace(*in.Name)
		}
		if in.Complexity != nil {
			m.Complexity = *in.Complexity
		}
		if in.TotalTimeSec != nil {
			m.TotalTimeSec = *in.TotalTimeSec
		}
		if in.Tags != nil {
			m.Tags = normalizeTags(*in.Tags)
		}
		if in.Intro != nil {
			m.Intro = *in.Intro
		}
		if in.Settings != nil {
			m.Settings = *in.Settings
		}
		fields := map[string]string{}
		validateModule(m, fields)
		if len(fields) > 0 {
			return apperr.Validation(fields)
		}
		if out, err = r.UpdateModule(ctx, m); err != nil {
			return err
		}
		out.QuestionCount, err = r.CountQuestions(ctx, id)
		return err
	})
	return out, err
}

// ArchiveModule hides a module from the library. Tests that use it keep it.
func (s *Service) ArchiveModule(ctx context.Context, id ModuleID) error {
	_, err := s.repo.ArchiveModule(ctx, id)
	return err
}

// CopyModule makes an unlocked copy of a module, questions, options and test
// cases included, so a locked module can be changed. Verification results
// are copied too: the content is identical.
func (s *Service) CopyModule(ctx context.Context, id ModuleID) (Module, error) {
	var out Module
	err := s.repo.InTx(ctx, func(r *Repository) error {
		src, err := r.GetModule(ctx, id, false)
		if err != nil {
			return err
		}
		questions, err := r.ListQuestions(ctx, id)
		if err != nil {
			return err
		}
		nm := NewModule{
			Type: src.Type, Name: truncateRunes("Copy of "+src.Name, MaxNameLen), Complexity: src.Complexity,
			TotalTimeSec: src.TotalTimeSec, Tags: src.Tags, Intro: src.Intro, Settings: src.Settings, CopiedFrom: &src.ID,
		}
		if p, err := identity.PrincipalFromContext(ctx); err == nil {
			nm.CreatedBy = &p.UserID
		}
		if out, err = r.CreateModule(ctx, nm); err != nil {
			return err
		}
		for _, q := range questions {
			row := RowOf(q)
			row.ModuleID = out.ID
			if row.Verification.Status == VerifyPending {
				row.Verification = Verification{Status: VerifyUnverified}
			}
			nq, err := r.CreateQuestion(ctx, row)
			if err != nil {
				return err
			}
			if err := r.ReplaceOptions(ctx, nq.ID, optionInputs(q.Options)); err != nil {
				return err
			}
			if err := r.ReplaceTestCases(ctx, nq.ID, caseInputs(q.TestCases)); err != nil {
				return err
			}
		}
		out.QuestionCount = len(questions)
		return nil
	})
	return out, err
}

// LockModule marks a module as used by a published test, after which it
// refuses edits. M4 calls it when it publishes a test. It is idempotent
// and refuses a module that is not ready: archived, empty, a question
// without text, a multiple-choice question without 2 to 5 options and
// exactly one correct, or a programming question whose reference solution
// has not passed Verify (FR-05).
func (s *Service) LockModule(ctx context.Context, id ModuleID) error {
	return s.repo.InTx(ctx, func(r *Repository) error {
		m, err := r.GetModule(ctx, id, true)
		if err != nil {
			return err
		}
		if m.Locked() {
			return nil
		}
		if m.ArchivedAt != nil {
			return errArchived
		}
		questions, err := r.ListQuestions(ctx, id)
		if err != nil {
			return err
		}
		if problems := Problems(m, questions); len(problems) > 0 {
			return &apperr.Error{
				Code:    apperr.CodeValidation,
				Message: fmt.Sprintf("module %q is not ready to publish", m.Name),
				Fields:  problems,
			}
		}
		_, err = r.LockModule(ctx, id)
		return err
	})
}

// Problems lists what keeps a module from being locked, keyed by
// "questions" or "questions.<n>" (1-based position). Empty means ready.
func Problems(m Module, questions []Question) map[string]string {
	p := map[string]string{}
	if len(questions) == 0 {
		p["questions"] = "add at least one question"
	}
	for i, q := range questions {
		key := fmt.Sprintf("questions.%d", i+1)
		switch {
		case strings.TrimSpace(q.Body) == "":
			p[key] = "question text is empty"
		case m.Type == ModuleMCQ && (len(q.Options) < MinOptions || correctCount(q.Options) != 1):
			p[key] = "needs 2 to 5 options with exactly one correct"
		case m.Type == ModuleProgramming && len(q.TestCases) == 0:
			p[key] = "needs at least one test case"
		case m.Type == ModuleProgramming && q.Verification.Status != VerifyPassed:
			p[key] = "the reference solution has not passed Verify"
		}
	}
	return p
}

// ---------- questions ----------

// ListQuestions returns a module's questions in order, answers included.
func (s *Service) ListQuestions(ctx context.Context, moduleID ModuleID) ([]Question, error) {
	m, err := s.repo.GetModule(ctx, moduleID, false)
	if err != nil {
		return nil, err
	}
	qs, err := s.repo.ListQuestions(ctx, moduleID)
	for i := range qs {
		qs[i].Type = m.Type
	}
	return qs, err
}

// GetQuestion returns one question, answers included.
func (s *Service) GetQuestion(ctx context.Context, id QuestionID) (Question, error) {
	q, err := s.repo.GetQuestion(ctx, id)
	if err != nil {
		return Question{}, err
	}
	m, err := s.repo.GetModule(ctx, q.ModuleID, false)
	if err != nil {
		return Question{}, err
	}
	q.Type = m.Type
	return q, nil
}

// CreateQuestion appends a question to a module.
func (s *Service) CreateQuestion(ctx context.Context, moduleID ModuleID, in QuestionInput) (Question, error) {
	bySlug, byID, err := s.languageSlugs(ctx)
	if err != nil {
		return Question{}, err
	}
	var out Question
	err = s.repo.InTx(ctx, func(r *Repository) error {
		m, err := editable(ctx, r, moduleID)
		if err != nil {
			return err
		}
		q := Question{
			ModuleID: moduleID, Type: m.Type, CompareMode: CompareTrimmed, StarterCode: map[string]string{},
			Verification: Verification{Status: VerifyUnverified},
		}
		if m.Type == ModuleMCQ {
			q.MaxScore = m.Settings.Points.Correct
		}
		if _, err := applyQuestion(&q, in, bySlug, byID); err != nil {
			return err
		}
		created, err := r.CreateQuestion(ctx, RowOf(q))
		if err != nil {
			return err
		}
		if in.Options != nil {
			if err := r.ReplaceOptions(ctx, created.ID, *in.Options); err != nil {
				return err
			}
		}
		out, err = r.GetQuestion(ctx, created.ID)
		out.Type = m.Type
		return err
	})
	return out, err
}

// UpdateQuestion changes a question. A change to the reference solution,
// its language, the limits or the compare mode resets Verify.
func (s *Service) UpdateQuestion(ctx context.Context, id QuestionID, in QuestionInput) (Question, error) {
	bySlug, byID, err := s.languageSlugs(ctx)
	if err != nil {
		return Question{}, err
	}
	var out Question
	err = s.repo.InTx(ctx, func(r *Repository) error {
		q, m, err := editableQuestion(ctx, r, id)
		if err != nil {
			return err
		}
		runChanged, err := applyQuestion(&q, in, bySlug, byID)
		if err != nil {
			return err
		}
		if runChanged {
			resetVerification(&q)
		}
		if _, err := r.UpdateQuestion(ctx, id, RowOf(q)); err != nil {
			return err
		}
		if in.Options != nil {
			if err := r.ReplaceOptions(ctx, id, *in.Options); err != nil {
				return err
			}
		}
		out, err = r.GetQuestion(ctx, id)
		out.Type = m.Type
		return err
	})
	return out, err
}

// DeleteQuestion removes a question from an unlocked module.
func (s *Service) DeleteQuestion(ctx context.Context, id QuestionID) error {
	return s.repo.InTx(ctx, func(r *Repository) error {
		if _, _, err := editableQuestion(ctx, r, id); err != nil {
			return err
		}
		return r.DeleteQuestion(ctx, id)
	})
}

// ReplaceTestCases replaces a programming question's test cases, sets its
// max score to the sum of their weights and resets Verify.
func (s *Service) ReplaceTestCases(ctx context.Context, id QuestionID, in ReplaceTestCases) (Question, error) {
	fields := map[string]string{}
	if len(in.Cases) > MaxTestCases {
		fields["cases"] = fmt.Sprintf("must have at most %d test cases", MaxTestCases)
	}
	total := 0.0
	for i := range in.Cases {
		c := &in.Cases[i]
		if c.Weight == 0 {
			c.Weight = 1
		}
		key := fmt.Sprintf("cases.%d", i)
		switch {
		case c.Weight < 0 || c.Weight > MaxPoints:
			fields[key+".weight"] = fmt.Sprintf("must be between 0 and %d", MaxPoints)
		case len(c.Stdin) > MaxCaseIOLen:
			fields[key+".stdin"] = "must be at most 256 KB"
		case len(c.ExpectedOutput) > MaxCaseIOLen:
			fields[key+".expected_output"] = "must be at most 256 KB"
		}
		total += c.Weight
	}
	if len(fields) > 0 {
		return Question{}, apperr.Validation(fields)
	}
	var out Question
	err := s.repo.InTx(ctx, func(r *Repository) error {
		q, m, err := editableQuestion(ctx, r, id)
		if err != nil {
			return err
		}
		if m.Type != ModuleProgramming {
			return apperr.Validation(map[string]string{"cases": "only programming questions have test cases"})
		}
		if err := r.ReplaceTestCases(ctx, id, in.Cases); err != nil {
			return err
		}
		q.MaxScore = total
		resetVerification(&q)
		if _, err := r.UpdateQuestion(ctx, id, RowOf(q)); err != nil {
			return err
		}
		out, err = r.GetQuestion(ctx, id)
		out.Type = m.Type
		return err
	})
	return out, err
}

// Verify queues a run of the reference solution against every test case.
// Only the worker talks to Judge0, so the result arrives later: the
// question's verification is pending until the verify job records it.
func (s *Service) Verify(ctx context.Context, id QuestionID) (Question, error) {
	cid, err := identity.CompanyFromContext(ctx)
	if err != nil {
		return Question{}, err
	}
	var out Question
	err = s.repo.InTx(ctx, func(r *Repository) error {
		q, m, err := editableQuestion(ctx, r, id)
		if err != nil {
			return err
		}
		fields := map[string]string{}
		switch {
		case m.Type != ModuleProgramming:
			fields["question"] = "only programming questions are verified"
		case strings.TrimSpace(q.ReferenceSource) == "":
			fields["reference_source"] = "add a reference solution first"
		case q.ReferenceLanguageID == nil:
			fields["reference_language_id"] = "choose the reference solution's language first"
		case len(q.TestCases) == 0:
			fields["test_cases"] = "add at least one test case first"
		}
		if len(fields) > 0 {
			return apperr.Validation(fields)
		}
		if s.jobs == nil || r.Tx() == nil {
			return apperr.New(apperr.CodeUnavailable, "verify is not available")
		}
		if _, err := r.SetVerifyPending(ctx, id); err != nil {
			return err
		}
		if _, err := s.jobs.InsertTx(ctx, r.Tx(), VerifyArgs{
			CompanyID: cid.UUID(), QuestionID: id.UUID(), Revision: q.Revision,
		}, nil); err != nil {
			return fmt.Errorf("enqueue verify: %w", err)
		}
		out, err = r.GetQuestion(ctx, id)
		out.Type = m.Type
		return err
	})
	return out, err
}

// ---------- helpers ----------

// editable loads a module for update and refuses a locked or archived one.
func editable(ctx context.Context, r *Repository, id ModuleID) (Module, error) {
	m, err := r.GetModule(ctx, id, true)
	if err != nil {
		return Module{}, err
	}
	if m.Locked() {
		return Module{}, errLocked
	}
	if m.ArchivedAt != nil {
		return Module{}, errArchived
	}
	return m, nil
}

func editableQuestion(ctx context.Context, r *Repository, id QuestionID) (Question, Module, error) {
	q, err := r.GetQuestion(ctx, id)
	if err != nil {
		return Question{}, Module{}, err
	}
	m, err := editable(ctx, r, q.ModuleID)
	if err != nil {
		return Question{}, Module{}, err
	}
	q.Type = m.Type
	return q, m, nil
}

func resetVerification(q *Question) {
	q.Revision++
	q.Verification = Verification{Status: VerifyUnverified}
}

// applyQuestion copies the fields set in in onto q and validates the
// result. It reports whether a field that Verify depends on changed.
func applyQuestion(q *Question, in QuestionInput, bySlug map[string]Language, byID map[LanguageID]Language) (bool, error) {
	fields := map[string]string{}
	prog := q.Type == ModuleProgramming
	runChanged := false

	if in.Body != nil {
		q.Body = *in.Body
		if len(q.Body) > MaxBodyLen {
			fields["body"] = "must be at most 50,000 characters"
		}
	}
	if in.ImageURL != nil {
		q.ImageURL = nil
		if u := strings.TrimSpace(*in.ImageURL); u != "" {
			q.ImageURL = &u
			if !validURL(u) {
				fields["image_url"] = "must be an http or https URL"
			}
		}
	}
	if in.Explanation != nil {
		q.Explanation = *in.Explanation
		if len(q.Explanation) > MaxIntroLen {
			fields["explanation"] = "must be at most 20,000 characters"
		}
	}
	if in.MaxScore != nil {
		if prog {
			fields["max_score"] = "a programming question scores the sum of its test case weights"
		} else if *in.MaxScore < 0 || *in.MaxScore > MaxPoints {
			fields["max_score"] = fmt.Sprintf("must be between 0 and %d", MaxPoints)
		} else {
			q.MaxScore = *in.MaxScore
		}
	}
	if in.Options != nil {
		opts := *in.Options
		switch {
		case prog:
			fields["options"] = "only multiple-choice questions have options"
		case len(opts) > MaxOptions:
			fields["options"] = "must have at most 5 options (A to E)"
		case correctCount(optionsOf(opts)) > 1:
			fields["options"] = "exactly one option is correct"
		}
		for i, o := range opts {
			if n := len(strings.TrimSpace(o.Body)); n == 0 || len(o.Body) > MaxOptionLen {
				fields[fmt.Sprintf("options.%d.body", i)] = "must be 1 to 5,000 characters"
			}
		}
	}

	progOnly := func(name string) {
		if !prog {
			fields[name] = "only for programming questions"
		}
	}
	if in.StarterCode != nil {
		progOnly("starter_code")
		code := map[string]string{}
		for slug, src := range *in.StarterCode {
			if _, ok := bySlug[slug]; !ok {
				fields["starter_code."+slug] = "unknown or disabled language"
			} else if len(src) > MaxSourceLen {
				fields["starter_code."+slug] = "must be at most 64 KB"
			} else if src != "" {
				code[slug] = src
			}
		}
		q.StarterCode = code
	}
	if in.ReferenceSource != nil {
		progOnly("reference_source")
		runChanged = runChanged || q.ReferenceSource != *in.ReferenceSource
		q.ReferenceSource = *in.ReferenceSource
		if len(q.ReferenceSource) > MaxSourceLen {
			fields["reference_source"] = "must be at most 64 KB"
		}
	}
	if in.ReferenceLanguageID != nil {
		progOnly("reference_language_id")
		var next *LanguageID
		if id := *in.ReferenceLanguageID; id != 0 {
			if _, ok := byID[id]; !ok {
				fields["reference_language_id"] = "unknown or disabled language"
			}
			next = &id
		}
		runChanged = runChanged || !samePtr(q.ReferenceLanguageID, next)
		q.ReferenceLanguageID = next
	}
	if in.CompareMode != nil {
		progOnly("compare_mode")
		if *in.CompareMode != CompareTrimmed && *in.CompareMode != CompareExact {
			fields["compare_mode"] = "must be one of: trimmed exact"
		}
		runChanged = runChanged || q.CompareMode != *in.CompareMode
		q.CompareMode = *in.CompareMode
	}
	if in.CPUTimeMs != nil {
		progOnly("cpu_time_ms")
		next := optionalInt(*in.CPUTimeMs)
		if next != nil && (*next < MinCPUTimeMs || *next > MaxCPUTimeMs) {
			fields["cpu_time_ms"] = fmt.Sprintf("must be 0 (default) or %d to %d", MinCPUTimeMs, MaxCPUTimeMs)
		}
		runChanged = runChanged || !samePtr(q.CPUTimeMs, next)
		q.CPUTimeMs = next
	}
	if in.MemoryKB != nil {
		progOnly("memory_kb")
		next := optionalInt(*in.MemoryKB)
		if next != nil && (*next < MinMemoryKB || *next > MaxMemoryKB) {
			fields["memory_kb"] = fmt.Sprintf("must be 0 (default) or %d to %d", MinMemoryKB, MaxMemoryKB)
		}
		runChanged = runChanged || !samePtr(q.MemoryKB, next)
		q.MemoryKB = next
	}
	if len(fields) > 0 {
		return false, apperr.Validation(fields)
	}
	return runChanged, nil
}

func validateModule(m Module, fields map[string]string) {
	if n := utf8.RuneCountInString(m.Name); n == 0 || n > MaxNameLen {
		fields["name"] = "must be 1 to 200 characters"
	}
	if !m.Complexity.Valid() {
		fields["complexity"] = "must be one of: easy medium complex"
	}
	if m.TotalTimeSec < 60 || m.TotalTimeSec > 86400 {
		fields["total_time_sec"] = "must be between 60 and 86400"
	}
	if len(m.Tags) > MaxTags {
		fields["tags"] = "must have at most 20 tags"
	}
	for _, t := range m.Tags {
		if utf8.RuneCountInString(t) > MaxTagLen {
			fields["tags"] = "each tag must be at most 50 characters"
		}
	}
	if len(m.Intro) > MaxIntroLen {
		fields["intro"] = "must be at most 20,000 characters"
	}
	for name, v := range map[string]float64{
		"settings.points.correct": m.Settings.Points.Correct,
		"settings.points.wrong":   m.Settings.Points.Wrong,
		"settings.points.blank":   m.Settings.Points.Blank,
	} {
		if v < -MaxPoints || v > MaxPoints {
			fields[name] = fmt.Sprintf("must be between -%d and %d", MaxPoints, MaxPoints)
		}
	}
}

// normalizeTags trims, lower-cases and de-duplicates tags, keeping order.
func normalizeTags(tags []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, t := range tags {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}

func correctCount(opts []Option) int {
	n := 0
	for _, o := range opts {
		if o.IsCorrect {
			n++
		}
	}
	return n
}

func optionsOf(in []OptionInput) []Option {
	out := make([]Option, len(in))
	for i, o := range in {
		out[i] = Option{Label: OptionLabel(i), Body: o.Body, IsCorrect: o.IsCorrect}
	}
	return out
}

func optionInputs(opts []Option) []OptionInput {
	out := make([]OptionInput, len(opts))
	for i, o := range opts {
		out[i] = OptionInput{Body: o.Body, IsCorrect: o.IsCorrect}
	}
	return out
}

func caseInputs(cases []TestCase) []TestCaseInput {
	out := make([]TestCaseInput, len(cases))
	for i, c := range cases {
		out[i] = TestCaseInput{Stdin: c.Stdin, ExpectedOutput: c.ExpectedOutput, Weight: c.Weight, IsSample: c.IsSample}
	}
	return out
}

func optionalInt(v int) *int {
	if v == 0 {
		return nil
	}
	return &v
}

func samePtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func validURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && len(s) <= 2000
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
