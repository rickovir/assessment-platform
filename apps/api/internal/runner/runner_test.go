package runner

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/tests"
)

func TestSessionCookie(t *testing.T) {
	keys := newSessionKeys([]byte("an invitation key of at least 32 bytes!"))
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	c := Claims{AttemptID: AttemptID(uuid.New()), CompanyID: identity.CompanyID(uuid.New()), ExpiresAt: now.Add(time.Hour)}
	v := keys.sign(c)

	got, err := keys.verify(v, now)
	require.NoError(t, err)
	assert.Equal(t, c, got)

	_, err = keys.verify(v, now.Add(time.Hour))
	assert.ErrorIs(t, err, errBadSession, "expired")

	other := newSessionKeys([]byte("another invitation key of 32+ bytes!!"))
	_, err = other.verify(v, now)
	assert.ErrorIs(t, err, errBadSession, "signed with another key")

	forged := keys.sign(Claims{AttemptID: c.AttemptID, CompanyID: identity.CompanyID(uuid.New()), ExpiresAt: c.ExpiresAt})
	body, _, _ := cut(forged)
	_, sig, _ := cut(v)
	_, err = keys.verify(body+"."+sig, now)
	assert.ErrorIs(t, err, errBadSession, "another company under the original signature")

	for _, bad := range []string{"", "x", "a.b", v + "x", "." + v} {
		_, err := keys.verify(bad, now)
		assert.ErrorIs(t, err, errBadSession, "%q", bad)
	}
}

func cut(s string) (string, string, bool) {
	for i := range s {
		if s[i] == '.' {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

func TestCanStart(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	m1, m2 := tests.TestModuleID(uuid.New()), tests.TestModuleID(uuid.New())
	cfg := tests.TestConfig{DeadlineAt: now.Add(time.Hour), Modules: []tests.ModuleConfig{{ID: m1, Position: 1}, {ID: m2, Position: 2}}}
	seq := cfg
	seq.Sequential = true
	started := now.Add(-time.Minute)
	deadline := now.Add(time.Minute)
	open := moduleRow{TestModuleID: m1, StartedAt: &started, DeadlineAt: &deadline}
	done := open
	done.SubmittedAt = &now
	inProgress := attemptRow{Status: AttemptInProgress}

	cases := []struct {
		name string
		a    attemptRow
		cfg  tests.TestConfig
		mods []moduleRow
		tm   tests.ModuleConfig
		want error
	}{
		{"first module", inProgress, cfg, nil, cfg.Modules[0], nil},
		{"any order when not sequential", inProgress, cfg, nil, cfg.Modules[1], nil},
		{"sequential waits for earlier modules", inProgress, seq, nil, seq.Modules[1], errOutOfOrder},
		{"sequential after the earlier one is submitted", inProgress, seq, []moduleRow{done}, seq.Modules[1], nil},
		{"one module open at a time", inProgress, cfg, []moduleRow{open}, cfg.Modules[1], errOtherOpen},
		{"resuming the open module", inProgress, cfg, []moduleRow{open}, cfg.Modules[0], nil},
		{"a submitted module", inProgress, cfg, []moduleRow{done}, cfg.Modules[0], errSubmitted},
		{"a finished attempt", attemptRow{Status: AttemptFinished}, cfg, nil, cfg.Modules[0], errFinished},
		{"after the test's deadline", inProgress, tests.TestConfig{DeadlineAt: now, Modules: cfg.Modules}, nil, cfg.Modules[0], errTestClosed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, canStart(c.a, c.cfg, c.mods, c.tm, now))
		})
	}
}

func TestModuleOpenUntilGrace(t *testing.T) {
	deadline := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	start := deadline.Add(-time.Hour)
	m := moduleRow{StartedAt: &start, DeadlineAt: &deadline}
	assert.True(t, m.open(deadline.Add(Grace-time.Millisecond)))
	assert.False(t, m.expired(deadline.Add(Grace-time.Millisecond)))
	assert.False(t, m.open(deadline.Add(Grace)))
	assert.True(t, m.expired(deadline.Add(Grace)))
	m.SubmittedAt = &deadline
	assert.False(t, m.open(start), "a submitted module is closed")
	assert.False(t, m.expired(deadline.Add(time.Hour)), "and never expires again")
}

func TestOptionShuffleIsStablePerModuleAttempt(t *testing.T) {
	q := library.CandidateQuestion{ID: library.QuestionID(uuid.New()), Type: library.ModuleMCQ}
	for i := range 5 {
		q.Options = append(q.Options, library.CandidateOption{ID: uuid.New(), Label: string(rune('A' + i))})
	}
	ma := uuid.New()
	a := candidateQuestion(q, ma, true)
	b := candidateQuestion(q, ma, true)
	assert.Equal(t, a.Options, b.Options, "a refresh shows the same order")
	assert.ElementsMatch(t, q.Options, a.Options)
	assert.Equal(t, q.Options, candidateQuestion(q, ma, false).Options, "no shuffle keeps the library order")
	assert.Equal(t, "A", q.Options[0].Label, "the library's slice is not reordered")
}
