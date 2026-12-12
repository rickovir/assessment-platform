package results

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/assessment-platform/api/internal/grading"
	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/platform/apperr"
	"github.com/assessment-platform/api/internal/runner"
	"github.com/assessment-platform/api/internal/tests"
)

// reviews is the data access the service needs (*Repository).
type reviews interface {
	SaveReview(ctx context.Context, id runner.AttemptID, in SaveReview, by *identity.UserID) (Review, error)
	GetReview(ctx context.Context, id runner.AttemptID) (Review, error)
	ListReviews(ctx context.Context, ids []runner.AttemptID) (map[runner.AttemptID]Review, error)
}

// Service is M7's logic. Every method is scoped to
// identity.CompanyFromContext: another company's test or attempt is
// not_found.
type Service struct {
	repo      reviews
	attempts  runner.AttemptReader
	tests     Tests
	questions Questions
	subs      Submissions
	timeline  Timeline
}

// NewService builds the service. A nil timeline means NoTimeline.
func NewService(repo reviews, attempts runner.AttemptReader, t Tests, q Questions, subs Submissions, timeline Timeline) *Service {
	if timeline == nil {
		timeline = NoTimeline{}
	}
	return &Service{repo: repo, attempts: attempts, tests: t, questions: q, subs: subs, timeline: timeline}
}

// ---------- results list ----------

// Results returns a test's attempts, sorted and filtered (FR-19).
func (s *Service) Results(ctx context.Context, testID tests.TestID, q ResultsQuery) (ResultsList, error) {
	if err := q.normalize(); err != nil {
		return ResultsList{}, err
	}
	t, err := s.tests.GetTest(ctx, testID)
	if err != nil {
		return ResultsList{}, err
	}
	recs, err := s.attempts.ForTest(ctx, testID)
	if err != nil {
		return ResultsList{}, err
	}
	people, err := s.candidates(ctx, testID)
	if err != nil {
		return ResultsList{}, err
	}
	ids := make([]runner.AttemptID, len(recs))
	for i, r := range recs {
		ids[i] = r.ID
	}
	flags := map[runner.AttemptID]int{}
	revs := map[runner.AttemptID]Review{}
	if len(ids) > 0 {
		if flags, err = s.timeline.FlagCounts(ctx, ids); err != nil {
			return ResultsList{}, err
		}
		if revs, err = s.repo.ListReviews(ctx, ids); err != nil {
			return ResultsList{}, err
		}
	}

	out := ResultsList{Test: resultsTest(t), Items: []ResultRow{}, Invited: invitedCount(t)}
	for _, r := range recs {
		row := ResultRow{
			AttemptID: r.ID, InvitationID: r.InvitationID, Candidate: people[r.InvitationID],
			Status: r.Status, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt, FinishReason: r.FinishReason,
			TotalEarned: r.TotalEarned, TotalPossible: r.TotalPossible, TotalScore: r.TotalScore, Passed: r.Passed,
			Modules: moduleScores(t.Modules, r.Modules), FlagCount: flags[r.ID],
		}
		if rv, ok := revs[r.ID]; ok {
			row.Rating, row.Notes = rv.Rating, rv.Notes
		}
		if q.keeps(row) {
			out.Items = append(out.Items, row)
		}
	}
	sortRows(out.Items, q)
	return out, nil
}

// normalize validates q and fills its defaults.
func (q *ResultsQuery) normalize() error {
	fields := map[string]string{}
	if q.Sort == "" {
		q.Sort = SortScore
	}
	if !q.Sort.Valid() {
		fields["sort"] = "must be one of: score name started_at finished_at rating flags"
	}
	if q.Status != "" && q.Status != runner.AttemptInProgress && q.Status != runner.AttemptFinished {
		fields["status"] = "must be one of: in_progress finished"
	}
	q.Search = strings.TrimSpace(q.Search)
	if len(fields) > 0 {
		return apperr.Validation(fields)
	}
	return nil
}

func (q ResultsQuery) keeps(r ResultRow) bool {
	if q.Status != "" && r.Status != q.Status {
		return false
	}
	if q.Passed != nil && (r.Passed == nil || *r.Passed != *q.Passed) {
		return false
	}
	if q.Search != "" {
		needle := strings.ToLower(q.Search)
		if !strings.Contains(strings.ToLower(r.Candidate.Name), needle) &&
			!strings.Contains(strings.ToLower(r.Candidate.Email), needle) {
			return false
		}
	}
	return true
}

// sortRows orders rows by q. Rows without a value for the key (no score
// yet, no rating, not finished) always come last; ties keep the oldest
// attempt first.
func sortRows(rows []ResultRow, q ResultsQuery) {
	dir := 1
	if q.Desc {
		dir = -1
	}
	slices.SortStableFunc(rows, func(a, b ResultRow) int {
		var c int
		switch q.Sort {
		case SortName:
			c = dir * cmp.Or(
				strings.Compare(strings.ToLower(a.Candidate.Name), strings.ToLower(b.Candidate.Name)),
				strings.Compare(strings.ToLower(a.Candidate.Email), strings.ToLower(b.Candidate.Email)))
		case SortStarted:
			c = dir * a.StartedAt.Compare(b.StartedAt)
		case SortFinished:
			c = nilsLast(a.FinishedAt == nil, b.FinishedAt == nil, func() int { return dir * a.FinishedAt.Compare(*b.FinishedAt) })
		case SortRating:
			c = nilsLast(a.Rating == nil, b.Rating == nil, func() int { return dir * cmp.Compare(*a.Rating, *b.Rating) })
		case SortFlags:
			c = dir * cmp.Compare(a.FlagCount, b.FlagCount)
		default: // score
			c = nilsLast(a.TotalScore == nil, b.TotalScore == nil, func() int { return dir * cmp.Compare(*a.TotalScore, *b.TotalScore) })
		}
		if c != 0 {
			return c
		}
		return a.StartedAt.Compare(b.StartedAt)
	})
}

func nilsLast(aNil, bNil bool, both func() int) int {
	switch {
	case aNil && bNil:
		return 0
	case aNil:
		return 1
	case bNil:
		return -1
	}
	return both()
}

// candidates maps each of a test's invitations to its candidate.
func (s *Service) candidates(ctx context.Context, testID tests.TestID) (map[tests.InvitationID]Candidate, error) {
	out := map[tests.InvitationID]Candidate{}
	f := tests.InvitationList{Limit: tests.MaxPageSize}
	for {
		page, err := s.tests.ListInvitations(ctx, testID, f)
		if err != nil {
			return nil, err
		}
		for _, inv := range page.Items {
			out[inv.ID] = Candidate{Name: inv.Candidate.Name, Email: inv.Candidate.Email}
		}
		if page.NextCursor == nil {
			return out, nil
		}
		f.Cursor = page.NextCursor
	}
}

func resultsTest(t tests.TestDetail) ResultsTest {
	out := ResultsTest{ID: t.ID, Name: t.Name, Modules: make([]ResultModule, len(t.Modules))}
	for i, m := range t.Modules {
		out.Modules[i] = ResultModule{ID: m.ID, Position: m.Position, Name: m.Module.Name, Type: m.Module.Type, PassingGrade: m.PassingGrade}
	}
	return out
}

func invitedCount(t tests.TestDetail) int {
	n := 0
	for _, c := range t.Invitations {
		n += c
	}
	return n
}

// moduleScores lines an attempt's module records up with the test's
// modules by TestModuleID (M5 returns them in start order).
func moduleScores(tms []tests.TestModule, recs []runner.ModuleRecord) []ModuleScore {
	out := make([]ModuleScore, len(tms))
	for i, tm := range tms {
		ms := ModuleScore{TestModuleID: tm.ID, Status: ModuleNotStarted}
		if r, ok := findModule(recs, tm.ID); ok {
			ms.Status, ms.Score, ms.Passed = moduleStatus(r), r.Score, r.Passed
		}
		out[i] = ms
	}
	return out
}

func findModule(recs []runner.ModuleRecord, id tests.TestModuleID) (runner.ModuleRecord, bool) {
	for _, r := range recs {
		if r.TestModuleID == id {
			return r, true
		}
	}
	return runner.ModuleRecord{}, false
}

func moduleStatus(r runner.ModuleRecord) ModuleStatus {
	switch {
	case r.SubmitReason != nil && *r.SubmitReason == runner.SubmitNotStarted, r.StartedAt == nil:
		return ModuleNotStarted
	case r.SubmittedAt == nil:
		return ModuleInProgress
	}
	return ModuleSubmitted
}

// ---------- attempt detail ----------

// Attempt returns one attempt with every answer for review (FR-20, FR-21).
func (s *Service) Attempt(ctx context.Context, id runner.AttemptID) (AttemptDetail, error) {
	rec, err := s.attempts.Attempt(ctx, id)
	if err != nil {
		return AttemptDetail{}, err
	}
	t, err := s.tests.GetTest(ctx, rec.TestID)
	if err != nil {
		return AttemptDetail{}, err
	}
	inv, err := s.tests.GetInvitation(ctx, rec.InvitationID)
	if err != nil {
		return AttemptDetail{}, err
	}
	events, err := s.timeline.ForAttempt(ctx, id)
	if err != nil {
		return AttemptDetail{}, err
	}
	flags, err := s.timeline.FlagCounts(ctx, []runner.AttemptID{id})
	if err != nil {
		return AttemptDetail{}, err
	}
	rv, err := s.repo.GetReview(ctx, id)
	if err != nil {
		return AttemptDetail{}, err
	}
	if events == nil {
		events = []IntegrityEvent{}
	}

	out := AttemptDetail{
		ID: rec.ID, Test: AttemptTest{ID: t.ID, Name: t.Name}, InvitationID: rec.InvitationID,
		Candidate: Candidate{Name: inv.Candidate.Name, Email: inv.Candidate.Email},
		Status:    rec.Status, StartedAt: rec.StartedAt, FinishedAt: rec.FinishedAt, FinishReason: rec.FinishReason,
		TotalEarned: rec.TotalEarned, TotalPossible: rec.TotalPossible, TotalScore: rec.TotalScore, Passed: rec.Passed,
		Modules:   make([]ModuleDetail, 0, len(t.Modules)),
		Integrity: Integrity{FlagCount: flags[id], Events: events},
		Review:    rv,
	}
	langs := languageNames{reader: s.questions, names: map[library.LanguageID]string{}}
	for _, tm := range t.Modules {
		md, err := s.moduleDetail(ctx, tm, rec.Modules, &langs)
		if err != nil {
			return AttemptDetail{}, err
		}
		out.Modules = append(out.Modules, md)
	}
	return out, nil
}

func (s *Service) moduleDetail(ctx context.Context, tm tests.TestModule, recs []runner.ModuleRecord, langs *languageNames) (ModuleDetail, error) {
	md := ModuleDetail{
		TestModuleID: tm.ID, Position: tm.Position, Name: tm.Module.Name, Type: tm.Module.Type,
		PassingGrade: tm.PassingGrade, TimeLimitSec: tm.TimeLimitSec, Status: ModuleNotStarted,
		Questions: []QuestionDetail{},
	}
	rec, started := findModule(recs, tm.ID)
	if started {
		md.Status = moduleStatus(rec)
		md.StartedAt, md.DeadlineAt, md.SubmittedAt, md.SubmitReason = rec.StartedAt, rec.DeadlineAt, rec.SubmittedAt, rec.SubmitReason
		md.Earned, md.MaxScore, md.Score, md.Passed = rec.Earned, rec.MaxScore, rec.Score, rec.Passed
	}

	view, err := s.questions.CandidateView(ctx, tm.ModuleID)
	if err != nil {
		return ModuleDetail{}, err
	}
	byID := make(map[library.QuestionID]library.CandidateQuestion, len(view))
	for _, q := range view {
		byID[q.ID] = q
	}
	order := rec.QuestionOrder
	if len(order) == 0 { // never opened: the library's order
		order = make([]library.QuestionID, len(view))
		for i, q := range view {
			order[i] = q.ID
		}
	}
	answers := make(map[library.QuestionID]runner.AnswerRecord, len(rec.Answers))
	for _, a := range rec.Answers {
		answers[a.QuestionID] = a
	}

	for i, qid := range order {
		cq, ok := byID[qid]
		if !ok {
			continue // removed from the library; a locked module keeps its questions
		}
		qd, err := s.questionDetail(ctx, cq, answers, langs)
		if err != nil {
			return ModuleDetail{}, err
		}
		qd.Number = i + 1
		md.TimeSpentSec += qd.TimeSpentSec
		md.Questions = append(md.Questions, qd)
	}
	return md, nil
}

func (s *Service) questionDetail(ctx context.Context, cq library.CandidateQuestion, answers map[library.QuestionID]runner.AnswerRecord,
	langs *languageNames,
) (QuestionDetail, error) {
	qd := QuestionDetail{ID: cq.ID, Type: cq.Type, Body: cq.Body, ImageURL: cq.ImageURL, MaxScore: cq.MaxScore, Options: []OptionDetail{}}
	gv, err := s.questions.GradingView(ctx, cq.ID)
	if err != nil {
		return QuestionDetail{}, err
	}
	a, hasAnswer := answers[cq.ID]
	if hasAnswer {
		qd.Score, qd.TimeSpentSec = a.Score, a.TimeSpentSec
		at := a.UpdatedAt
		qd.AnsweredAt = &at
	}

	switch cq.Type {
	case library.ModuleMCQ:
		for _, o := range cq.Options {
			sel := hasAnswer && a.Response.OptionID != nil && *a.Response.OptionID == o.ID
			qd.Answered = qd.Answered || sel
			qd.Options = append(qd.Options, OptionDetail{ID: o.ID, Label: o.Label, Body: o.Body, Correct: o.ID == gv.CorrectOptionID, Selected: sel})
		}
	case library.ModuleProgramming:
		code := &CodeAnswer{}
		if hasAnswer {
			code.LanguageID = a.Response.LanguageID
			if a.Response.Source != nil {
				code.Source = *a.Response.Source
			}
			if code.LanguageID != nil {
				code.Language = langs.name(ctx, *code.LanguageID)
			}
			sub, err := s.subs.Latest(ctx, a.ID, grading.KindSubmit)
			switch {
			case err == nil:
				code.Submission = submissionDetail(sub, gv.Cases)
				qd.Answered = true
			case !apperr.Is(err, apperr.CodeNotFound):
				return QuestionDetail{}, err
			}
		}
		qd.Code = code
	}
	return qd, nil
}

func submissionDetail(sub grading.Submission, cases []library.GradingCase) *SubmissionDetail {
	byID := make(map[library.TestCaseID]library.GradingCase, len(cases))
	for _, c := range cases {
		byID[c.ID] = c
	}
	out := &SubmissionDetail{
		ID: sub.ID, Status: sub.Status, LanguageID: sub.LanguageID, Source: sub.Source, Score: sub.Score, MaxScore: sub.MaxScore,
		Error: sub.Error, Revision: sub.Revision, GradedAt: sub.GradedAt, CreatedAt: sub.CreatedAt,
		Cases: make([]CaseDetail, len(sub.Cases)),
	}
	for i, c := range sub.Cases {
		cd := CaseDetail{CaseResult: c}
		if c.TestCaseID != nil {
			if gc, ok := byID[*c.TestCaseID]; ok {
				stdin, want := gc.Stdin, gc.ExpectedOutput
				cd.Stdin, cd.ExpectedOutput = &stdin, &want
			}
		}
		out.Cases[i] = cd
	}
	return out
}

// languageNames caches display names for one request.
type languageNames struct {
	reader library.LanguageReader
	names  map[library.LanguageID]string
}

func (l *languageNames) name(ctx context.Context, id library.LanguageID) *string {
	if n, ok := l.names[id]; ok {
		return &n
	}
	lang, err := l.reader.Language(ctx, id)
	if err != nil {
		return nil // an unknown language shows its ID only
	}
	l.names[id] = lang.DisplayName
	return &lang.DisplayName
}

// ---------- review ----------

// Review returns an attempt's rating and notes.
func (s *Service) Review(ctx context.Context, id runner.AttemptID) (Review, error) {
	if _, err := s.attempts.Attempt(ctx, id); err != nil {
		return Review{}, err
	}
	return s.repo.GetReview(ctx, id)
}

// SaveReview sets an attempt's rating (1 to 5, or none) and notes (FR-22).
func (s *Service) SaveReview(ctx context.Context, id runner.AttemptID, in SaveReview) (Review, error) {
	fields := map[string]string{}
	if in.Rating != nil && (*in.Rating < 1 || *in.Rating > 5) {
		fields["rating"] = "must be 1 to 5, or null"
	}
	if utf8.RuneCountInString(in.Notes) > MaxNotes {
		fields["notes"] = "must be at most 10000 characters"
	}
	if len(fields) > 0 {
		return Review{}, apperr.Validation(fields)
	}
	if _, err := s.attempts.Attempt(ctx, id); err != nil {
		return Review{}, err
	}
	var by *identity.UserID
	if p, err := identity.PrincipalFromContext(ctx); err == nil {
		by = &p.UserID
	}
	return s.repo.SaveReview(ctx, id, in, by)
}
