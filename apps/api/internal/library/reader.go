package library

import (
	"context"
	"time"

	"github.com/assessment-platform/api/internal/execution"
)

// QuestionReader is M3's read contract for other modules (Modules tab,
// Shared contracts). Both methods are scoped to identity.CompanyFromContext:
// M5 scopes the candidate's request with identity.WithCompany, M6's jobs
// with the company stored on the row they grade.
type QuestionReader interface {
	// CandidateView returns a module's questions in order as a candidate
	// may see them: no correct option, explanation, reference solution or
	// hidden test case.
	CandidateView(ctx context.Context, moduleID ModuleID) ([]CandidateQuestion, error)
	// GradingView returns everything needed to grade an answer.
	GradingView(ctx context.Context, questionID QuestionID) (GradingQuestion, error)
}

// LanguageReader resolves a language (for its Judge0 ID). Languages are
// global, so it needs no company scope.
type LanguageReader interface {
	Language(ctx context.Context, id LanguageID) (Language, error)
}

// ModuleLocker is what M4 calls when it publishes a test.
type ModuleLocker interface {
	LockModule(ctx context.Context, moduleID ModuleID) error
}

var (
	_ QuestionReader = (*Service)(nil)
	_ LanguageReader = (*Service)(nil)
	_ ModuleLocker   = (*Service)(nil)
)

// CandidateView implements QuestionReader.
func (s *Service) CandidateView(ctx context.Context, moduleID ModuleID) ([]CandidateQuestion, error) {
	m, err := s.repo.GetModule(ctx, moduleID, false)
	if err != nil {
		return nil, err
	}
	qs, err := s.repo.ListQuestions(ctx, moduleID)
	if err != nil {
		return nil, err
	}
	out := make([]CandidateQuestion, len(qs))
	for i, q := range qs {
		cq := CandidateQuestion{
			ID: q.ID, Type: m.Type, Position: q.Position, Body: q.Body, ImageURL: q.ImageURL, MaxScore: q.MaxScore,
		}
		switch m.Type {
		case ModuleMCQ:
			cq.Options = make([]CandidateOption, len(q.Options))
			for j, o := range q.Options {
				cq.Options[j] = CandidateOption{ID: o.ID, Label: o.Label, Body: o.Body}
			}
		case ModuleProgramming:
			cq.StarterCode = q.StarterCode
			cq.Samples = []SampleCase{}
			for _, c := range q.TestCases {
				if c.IsSample {
					cq.Samples = append(cq.Samples, SampleCase{Stdin: c.Stdin, ExpectedOutput: c.ExpectedOutput})
				} else {
					cq.HiddenCaseCount++
				}
			}
			cq.CPUTimeMs = int(execution.DefaultCPUTime / time.Millisecond)
			if q.CPUTimeMs != nil {
				cq.CPUTimeMs = *q.CPUTimeMs
			}
			cq.MemoryKB = execution.DefaultMemoryKB
			if q.MemoryKB != nil {
				cq.MemoryKB = *q.MemoryKB
			}
		}
		out[i] = cq
	}
	return out, nil
}

// GradingView implements QuestionReader.
func (s *Service) GradingView(ctx context.Context, questionID QuestionID) (GradingQuestion, error) {
	q, err := s.repo.GetQuestion(ctx, questionID)
	if err != nil {
		return GradingQuestion{}, err
	}
	m, err := s.repo.GetModule(ctx, q.ModuleID, false)
	if err != nil {
		return GradingQuestion{}, err
	}
	g := GradingQuestion{ID: q.ID, ModuleID: q.ModuleID, Type: m.Type, MaxScore: q.MaxScore, CompareMode: q.CompareMode}
	switch m.Type {
	case ModuleMCQ:
		g.Points = m.Settings.Points
		g.Points.Correct = q.MaxScore
		for _, o := range q.Options {
			if o.IsCorrect {
				g.CorrectOptionID = o.ID
			}
		}
	case ModuleProgramming:
		g.Cases = make([]GradingCase, len(q.TestCases))
		for i, c := range q.TestCases {
			g.Cases[i] = GradingCase{
				ID: c.ID, Position: c.Position, Stdin: c.Stdin, ExpectedOutput: c.ExpectedOutput,
				Weight: c.Weight, IsSample: c.IsSample,
			}
		}
		if q.CPUTimeMs != nil {
			g.CPUTimeMs = *q.CPUTimeMs
		}
		if q.MemoryKB != nil {
			g.MemoryKB = *q.MemoryKB
		}
	}
	return g, nil
}

// RunLimits returns the question's limits for execution.RunRequest (zero
// fields keep M2's defaults).
func (g GradingQuestion) RunLimits() execution.Limits {
	var cpu, mem *int
	if g.CPUTimeMs > 0 {
		cpu = &g.CPUTimeMs
	}
	if g.MemoryKB > 0 {
		mem = &g.MemoryKB
	}
	return runLimits(cpu, mem)
}

// RunCompare returns the question's compare mode for execution.RunRequest.
func (g GradingQuestion) RunCompare() execution.CompareMode { return runCompare(g.CompareMode) }
