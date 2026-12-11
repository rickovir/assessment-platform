package grading

import (
	"context"
	"fmt"

	"github.com/assessment-platform/api/internal/library"
)

// GradeMCQ scores one multiple-choice answer (FR-14): the question's points
// for the correct option (its max score), the module's wrong points for any
// other option, its blank points when nothing was chosen.
func GradeMCQ(q library.GradingQuestion, selected *library.OptionID) float64 {
	switch {
	case selected == nil:
		return Round2(q.Points.Blank)
	case *selected == q.CorrectOptionID:
		return Round2(q.Points.Correct)
	default:
		return Round2(q.Points.Wrong)
	}
}

// MCQGrader grades multiple-choice answers synchronously, the moment the
// module is submitted.
type MCQGrader struct{}

// Type implements Grader.
func (MCQGrader) Type() library.ModuleType { return library.ModuleMCQ }

// Grade implements Grader. It never returns pending.
func (MCQGrader) Grade(_ context.Context, q library.GradingQuestion, a Answer) (float64, bool, error) {
	if q.Type != library.ModuleMCQ {
		return 0, false, fmt.Errorf("grading: question %s is %s, not mcq", q.ID, q.Type)
	}
	return GradeMCQ(q, a.SelectedOptionID), false, nil
}
