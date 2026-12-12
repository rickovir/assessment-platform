package integrity

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/assessment-platform/api/internal/platform/apperr"
	"github.com/assessment-platform/api/internal/runner"
)

type fakeStore struct {
	stored   int
	inserted []NewEvent
}

func (f *fakeStore) Count(context.Context, runner.AttemptID) (int, error) { return f.stored, nil }
func (f *fakeStore) Insert(_ context.Context, _ runner.AttemptID, ev []NewEvent) (int, error) {
	f.inserted = append(f.inserted, ev...)
	return len(ev), nil
}
func (f *fakeStore) List(context.Context, runner.AttemptID) ([]Event, error) { return nil, nil }
func (f *fakeStore) CountByAttempt(context.Context, []runner.AttemptID) (map[runner.AttemptID]int, error) {
	return nil, nil
}

type fakeAttempts struct{ rec runner.AttemptRecord }

func (f fakeAttempts) Attempt(context.Context, runner.AttemptID) (runner.AttemptRecord, error) {
	return f.rec, nil
}

func newEvents(n int, typ EventType) []NewEvent {
	out := make([]NewEvent, n)
	for i := range out {
		out[i] = NewEvent{ClientID: uuid.New(), Type: typ, OccurredAt: time.Now()}
	}
	return out
}

func TestRecordStopsAtTheCap(t *testing.T) {
	st := &fakeStore{stored: MaxPerAttempt - 2}
	svc := NewService(st, fakeAttempts{runner.AttemptRecord{StartedAt: time.Now().Add(-time.Hour)}})
	got, err := svc.Record(context.Background(), runner.AttemptID{}, RecordBatch{Events: newEvents(5, TabHidden)})
	require.NoError(t, err)
	assert.Equal(t, 2, got.Recorded)

	st.stored = MaxPerAttempt
	got, err = svc.Record(context.Background(), runner.AttemptID{}, RecordBatch{Events: newEvents(1, TabHidden)})
	require.NoError(t, err)
	assert.Equal(t, 0, got.Recorded, "full: accepted and dropped, so the browser stops retrying")
}

func TestValidate(t *testing.T) {
	neg := -1
	one := 1
	cases := map[string]struct {
		in    RecordBatch
		field string
	}{
		"empty":           {RecordBatch{}, "events"},
		"too many":        {RecordBatch{Events: newEvents(MaxBatch+1, WindowBlur)}, "events"},
		"no client id":    {RecordBatch{Events: []NewEvent{{Type: TabHidden, OccurredAt: time.Now()}}}, "events.0.client_id"},
		"unknown type":    {RecordBatch{Events: []NewEvent{{ClientID: uuid.New(), Type: "copy", OccurredAt: time.Now()}}}, "events.0.type"},
		"no time":         {RecordBatch{Events: []NewEvent{{ClientID: uuid.New(), Type: TabHidden}}}, "events.0.occurred_at"},
		"paste no length": {RecordBatch{Events: []NewEvent{{ClientID: uuid.New(), Type: Paste, OccurredAt: time.Now()}}}, "events.0.paste_length"},
		"paste negative": {RecordBatch{Events: []NewEvent{{ClientID: uuid.New(), Type: Paste, OccurredAt: time.Now(), PasteLength: &neg}}},
			"events.0.paste_length"},
		"length on blur": {RecordBatch{Events: []NewEvent{{ClientID: uuid.New(), Type: WindowBlur, OccurredAt: time.Now(), PasteLength: &one}}},
			"events.0.paste_length"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			err := validate(c.in)
			var ae *apperr.Error
			require.ErrorAs(t, err, &ae)
			assert.Equal(t, apperr.CodeValidation, ae.Code)
			assert.Contains(t, ae.Fields, c.field)
		})
	}
	ok := RecordBatch{Events: []NewEvent{{ClientID: uuid.New(), Type: Paste, OccurredAt: time.Now(), PasteLength: &one}}}
	assert.NoError(t, validate(ok))
}
