package results

import (
	"bytes"
	"context"
	"encoding/csv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/assessment-platform/api/internal/platform/apperr"
	"github.com/assessment-platform/api/internal/runner"
	"github.com/assessment-platform/api/internal/tests"
)

func row(name string, score *float64, rating *int, flags int, startedMin int) ResultRow {
	return ResultRow{
		AttemptID: runner.AttemptID(uuid.New()), Candidate: Candidate{Name: name, Email: name + "@x.test"},
		TotalScore: score, Rating: rating, FlagCount: flags,
		StartedAt: time.Date(2026, 12, 1, 9, startedMin, 0, 0, time.UTC),
	}
}

func names(rows []ResultRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Candidate.Name
	}
	return out
}

func TestSortRows(t *testing.T) {
	rows := []ResultRow{
		row("cy", nil, nil, 0, 1),
		row("ann", ptr(80.0), ptr(2), 3, 2),
		row("bob", ptr(95.5), nil, 1, 3),
		row("dee", ptr(80.0), ptr(5), 0, 4),
	}
	sortRows(rows, ResultsQuery{Sort: SortScore, Desc: true})
	assert.Equal(t, []string{"bob", "ann", "dee", "cy"}, names(rows), "ties keep the older attempt first; no score last")
	sortRows(rows, ResultsQuery{Sort: SortScore})
	assert.Equal(t, []string{"ann", "dee", "bob", "cy"}, names(rows), "no score last when ascending too")
	sortRows(rows, ResultsQuery{Sort: SortRating, Desc: true})
	assert.Equal(t, []string{"dee", "ann", "cy", "bob"}, names(rows))
	sortRows(rows, ResultsQuery{Sort: SortFlags, Desc: true})
	assert.Equal(t, []string{"ann", "bob", "cy", "dee"}, names(rows))
	sortRows(rows, ResultsQuery{Sort: SortName})
	assert.Equal(t, []string{"ann", "bob", "cy", "dee"}, names(rows))
}

func TestQueryFilters(t *testing.T) {
	q := ResultsQuery{Search: "  ANN ", Passed: ptr(true)}
	require.NoError(t, q.normalize())
	assert.Equal(t, SortScore, q.Sort)
	r := row("Ann", ptr(90.0), nil, 0, 0)
	assert.False(t, q.keeps(r), "not passed yet")
	r.Passed = ptr(true)
	assert.True(t, q.keeps(r))
	r.Candidate.Name, r.Candidate.Email = "Bob", "bob@x.test"
	assert.False(t, q.keeps(r))

	bad := ResultsQuery{Sort: "rank", Status: "done"}
	err := bad.normalize()
	assert.True(t, apperr.Is(err, apperr.CodeValidation))
	var ae *apperr.Error
	require.ErrorAs(t, err, &ae)
	assert.Contains(t, ae.Fields, "sort")
	assert.Contains(t, ae.Fields, "status")
}

func TestModuleScoresMatchByTestModule(t *testing.T) {
	a, b := tests.TestModuleID(uuid.New()), tests.TestModuleID(uuid.New())
	now := time.Now()
	notStarted := runner.SubmitNotStarted
	recs := []runner.ModuleRecord{ // start order: b first
		{TestModuleID: b, StartedAt: &now, SubmittedAt: &now, Score: ptr(70.0), Passed: ptr(true)},
		{TestModuleID: a, SubmittedAt: &now, SubmitReason: &notStarted},
	}
	got := moduleScores([]tests.TestModule{{ID: a}, {ID: b}}, recs)
	require.Len(t, got, 2)
	assert.Equal(t, a, got[0].TestModuleID)
	assert.Equal(t, ModuleNotStarted, got[0].Status)
	assert.Equal(t, ModuleSubmitted, got[1].Status)
	assert.InDelta(t, 70.0, *got[1].Score, 0.001)
}

func TestWriteCSV(t *testing.T) {
	finished := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	list := ResultsList{
		Test: ResultsTest{Modules: []ResultModule{{Name: "Quiz"}, {Name: "=Code"}}},
		Items: []ResultRow{{
			Candidate: Candidate{Name: "+Ann", Email: "ann@x.test"}, Status: runner.AttemptFinished,
			StartedAt: finished.Add(-time.Hour), FinishedAt: &finished,
			TotalScore: ptr(66.666), TotalEarned: ptr(2.0), TotalPossible: ptr(3.0), Passed: ptr(true),
			Modules: []ModuleScore{{Score: ptr(100.0)}, {}}, FlagCount: 2, Rating: ptr(4), Notes: "@SUM(1)",
		}},
	}
	var b bytes.Buffer
	require.NoError(t, WriteCSV(&b, list))
	rows, err := csv.NewReader(&b).ReadAll()
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, []string{
		"Candidate", "Email", "Status", "Started at", "Finished at", "Total score (%)", "Earned", "Possible", "Result",
		"Quiz (%)", "'=Code (%)", "Integrity flags", "Rating", "Notes",
	}, rows[0])
	assert.Equal(t, []string{
		"'+Ann", "ann@x.test", "finished", "2026-12-01T09:00:00Z", "2026-12-01T10:00:00Z", "66.67", "2.00", "3.00", "pass",
		"100.00", "", "2", "4", "'@SUM(1)",
	}, rows[1])
}

func TestFileName(t *testing.T) {
	assert.Equal(t, "backend-hiring-2026", fileName("Backend Hiring 2026!"))
	assert.Equal(t, "test", fileName("日本"))
}

func TestNoTimeline(t *testing.T) {
	ev, err := NoTimeline{}.ForAttempt(context.Background(), runner.AttemptID{})
	require.NoError(t, err)
	assert.Empty(t, ev)
	assert.NotNil(t, ev)
}
