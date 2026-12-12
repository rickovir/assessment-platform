package runner

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/assessment-platform/api/internal/grading"
	"github.com/assessment-platform/api/internal/platform/apperr"
	"github.com/assessment-platform/api/internal/tests"
)

// SubmissionGraded implements grading.ScoreRecorder. M6 calls it in the
// submission's company scope after every Submit is graded, re-graded or
// fails. Only the answer's latest Submit counts; the answer's score is set
// and, when its module is already submitted, the module and attempt totals
// are recomputed. Running it twice for one revision changes nothing.
func (s *Service) SubmissionGraded(ctx context.Context, g grading.GradedSubmission) error {
	a, err := s.repo.GetAnswer(ctx, g.AnswerID)
	if apperr.Is(err, apperr.CodeNotFound) {
		slog.InfoContext(ctx, "graded submission has no answer; ignored", "submission_id", g.SubmissionID.String())
		return nil
	}
	if err != nil {
		return err
	}
	latest, err := s.subs.Latest(ctx, g.AnswerID, grading.KindSubmit)
	if err != nil {
		return err
	}
	if latest.ID != g.SubmissionID {
		return nil // an older submit: the last submit counts
	}
	m, err := s.repo.GetModule(ctx, a.ModuleAttemptID)
	if err != nil {
		return err
	}
	score := 0.0
	if g.Status == grading.StatusGraded {
		score = g.Score
	}
	return s.repo.InTx(ctx, func(r *Repository) error {
		// Lock the attempt: module submits and finishing take the same lock.
		att, err := r.GetAttempt(ctx, m.AttemptID, true)
		if err != nil {
			return err
		}
		if err := r.SetAnswerScore(ctx, a.ID, &score); err != nil {
			return err
		}
		m, err := r.GetModule(ctx, a.ModuleAttemptID)
		if err != nil || m.SubmittedAt == nil {
			return err // still open: the module submit grades it
		}
		cfg, err := s.tests.Test(ctx, att.TestID)
		if err != nil {
			return err
		}
		tm, ok := findTestModule(cfg, m.TestModuleID)
		if !ok {
			return errNoModule
		}
		answers, err := r.ListAnswers(ctx, m.ID)
		if err != nil {
			return err
		}
		earned := 0.0
		for _, an := range answers {
			if an.Score != nil {
				earned += *an.Score
			}
		}
		possible := 0.0
		if m.MaxScore != nil {
			possible = *m.MaxScore
		}
		if err := r.SetModuleScore(ctx, m.ID, grading.ScoreModule(earned, possible, tm.PassingGrade)); err != nil {
			return err
		}
		if att.Status != AttemptFinished {
			return nil
		}
		total, err := s.testScore(ctx, r, att.ID)
		if err != nil {
			return err
		}
		return r.SetAttemptTotals(ctx, att.ID, total)
	})
}

// ---------- AttemptReader (M7) ----------

// Attempt implements AttemptReader.
func (s *Service) Attempt(ctx context.Context, id AttemptID) (AttemptRecord, error) {
	a, err := s.repo.GetAttempt(ctx, id, false)
	if err != nil {
		return AttemptRecord{}, err
	}
	mods, err := s.repo.ListModules(ctx, id)
	if err != nil {
		return AttemptRecord{}, err
	}
	answers, err := s.repo.ListAttemptAnswers(ctx, id)
	if err != nil {
		return AttemptRecord{}, err
	}
	byModule := map[uuid.UUID][]AnswerRecord{}
	for _, an := range answers {
		byModule[an.ModuleAttemptID] = append(byModule[an.ModuleAttemptID], AnswerRecord{
			ID: an.ID, QuestionID: an.QuestionID, Response: an.Response, Score: an.Score,
			TimeSpentSec: an.TimeSpentSec, UpdatedAt: an.UpdatedAt,
		})
	}
	return record(a, mods, byModule), nil
}

// ForTest implements AttemptReader.
func (s *Service) ForTest(ctx context.Context, testID tests.TestID) ([]AttemptRecord, error) {
	rows, err := s.repo.ListAttemptsByTest(ctx, testID)
	if err != nil {
		return nil, err
	}
	out := make([]AttemptRecord, len(rows))
	for i, a := range rows {
		mods, err := s.repo.ListModules(ctx, a.ID)
		if err != nil {
			return nil, err
		}
		out[i] = record(a, mods, nil)
	}
	return out, nil
}

func record(a attemptRow, mods []moduleRow, answers map[uuid.UUID][]AnswerRecord) AttemptRecord {
	out := AttemptRecord{
		ID: a.ID, InvitationID: a.InvitationID, TestID: a.TestID, Status: a.Status, StartedAt: a.StartedAt,
		FinishedAt: a.FinishedAt, FinishReason: a.FinishReason, TotalEarned: a.TotalEarned,
		TotalPossible: a.TotalPossible, TotalScore: a.TotalScore, Passed: a.Passed,
		Modules: make([]ModuleRecord, len(mods)),
	}
	for i, m := range mods {
		as := answers[m.ID]
		if as == nil {
			as = []AnswerRecord{}
		}
		out.Modules[i] = ModuleRecord{
			ID: m.ID, TestModuleID: m.TestModuleID, StartedAt: m.StartedAt, DeadlineAt: m.DeadlineAt,
			SubmittedAt: m.SubmittedAt, SubmitReason: m.SubmitReason, QuestionOrder: m.QuestionOrder,
			Earned: m.Earned, MaxScore: m.MaxScore, Score: m.Score, Passed: m.Passed, Answers: as,
		}
	}
	return out
}
