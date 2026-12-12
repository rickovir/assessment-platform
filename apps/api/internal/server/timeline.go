package server

import (
	"context"

	"github.com/assessment-platform/api/internal/integrity"
	"github.com/assessment-platform/api/internal/results"
	"github.com/assessment-platform/api/internal/runner"
)

// Timeline adapts M8's integrity.Timeline to the results.Timeline M7 reads,
// so neither module imports the other.
func Timeline(t integrity.Timeline) results.Timeline {
	return timeline{t}
}

type timeline struct{ t integrity.Timeline }

// ForAttempt implements results.Timeline.
func (a timeline) ForAttempt(ctx context.Context, id runner.AttemptID) ([]results.IntegrityEvent, error) {
	events, err := a.t.ForAttempt(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]results.IntegrityEvent, len(events))
	for i, e := range events {
		out[i] = results.IntegrityEvent{
			Type: string(e.Type), OccurredAt: e.OccurredAt, QuestionID: e.QuestionID, PasteLength: e.PasteLength,
		}
	}
	return out, nil
}

// FlagCounts implements results.Timeline.
func (a timeline) FlagCounts(ctx context.Context, ids []runner.AttemptID) (map[runner.AttemptID]int, error) {
	return a.t.FlagCounts(ctx, ids)
}
