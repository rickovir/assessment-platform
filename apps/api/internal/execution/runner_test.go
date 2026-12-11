package execution

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOutputMatches(t *testing.T) {
	cases := []struct {
		got, want string
		mode      CompareMode
		match     bool
	}{
		{"1 2\n3\n", "1 2\n3", CompareTrimmed, true},
		{"1 2  \r\n3\t\n\n\n", "1 2\n3", CompareTrimmed, true},
		{" 1", "1", CompareTrimmed, false}, // leading space counts
		{"1\n\n2", "1\n2", CompareTrimmed, false},
		{"", "", CompareTrimmed, true},
		{"1\n", "1", CompareExact, false},
		{"1", "1", CompareExact, true},
	}
	for _, c := range cases {
		assert.Equal(t, c.match, OutputMatches(c.got, c.want, c.mode), "%q vs %q mode %d", c.got, c.want, c.mode)
	}
}

func TestCut(t *testing.T) {
	s, cutted := cut("abc", 3)
	assert.Equal(t, "abc", s)
	assert.False(t, cutted)

	s, cutted = cut("ab€", 4) // € is 3 bytes: ab + 2 of its bytes
	assert.Equal(t, "ab", s)
	assert.True(t, cutted)

	s, _ = cut("a€b", 4)
	assert.Equal(t, "a€", s)

	bin := string([]byte{0xff, 0xfe, 0xfd, 0xfc, 0xfb})
	s, _ = cut(bin, 4)
	assert.Len(t, s, 4, "bytes that are not UTF-8 are kept")
}

func TestNormalizeWallTimeFollowsCPU(t *testing.T) {
	r := RunRequest{LanguageID: 1, Source: "x", Cases: []TestCase{{}}}
	n, err := r.normalize()
	require.NoError(t, err)
	assert.Equal(t, Limits{CPUTime: 2 * time.Second, WallTime: 5 * time.Second, MemoryKB: 65536}, n.Limits)

	r.Limits.CPUTime = 12 * time.Second
	n, err = r.normalize()
	require.NoError(t, err)
	assert.Equal(t, 20*time.Second, n.Limits.WallTime)
}

func TestFakeRunnerDefaultsToAccepted(t *testing.T) {
	var f FakeRunner
	id, err := f.Submit(context.Background(), RunRequest{
		LanguageID: 71, Source: "print(1)",
		Cases: []TestCase{{ExpectedOutput: "1\n"}, {ExpectedOutput: "2\n"}},
	})
	require.NoError(t, err)
	res, err := f.Result(context.Background(), id)
	require.NoError(t, err)
	assert.True(t, res.Done)
	require.Len(t, res.Cases, 2)
	assert.Equal(t, StatusAccepted, res.Cases[1].Status)
	assert.Equal(t, "2\n", res.Cases[1].Stdout)
	require.Len(t, f.Submitted(), 1)
	assert.Equal(t, DefaultCPUTime, f.Submitted()[0].Limits.CPUTime, "defaults applied")
}

func TestFakeRunnerScriptAndPolling(t *testing.T) {
	f := &FakeRunner{
		Script:       Statuses(StatusAccepted, StatusWrongAnswer, StatusTimeLimitExceeded),
		PendingPolls: 2,
	}
	id, err := f.Submit(context.Background(), RunRequest{
		LanguageID: 60, Source: "package main", Cases: make([]TestCase, 4),
	})
	require.NoError(t, err)

	res, err := f.Result(context.Background(), id)
	require.NoError(t, err)
	assert.False(t, res.Done)
	assert.Equal(t, StatusQueued, res.Cases[0].Status)

	res, err = Wait(context.Background(), f, id, time.Millisecond)
	require.NoError(t, err)
	assert.True(t, res.Done)
	got := make([]Status, len(res.Cases))
	for i, c := range res.Cases {
		got[i] = c.Status
	}
	assert.Equal(t, []Status{StatusAccepted, StatusWrongAnswer, StatusTimeLimitExceeded, StatusTimeLimitExceeded}, got)
	assert.False(t, res.Cases[1].Status.Passed())
}

func TestFakeRunnerErrors(t *testing.T) {
	f := &FakeRunner{}
	_, err := f.Submit(context.Background(), RunRequest{LanguageID: 71, Source: strings.Repeat("a", MaxSourceBytes+1), Cases: []TestCase{{}}})
	assert.ErrorIs(t, err, ErrInvalidRequest)

	_, err = f.Result(context.Background(), "nope")
	assert.ErrorIs(t, err, ErrNotFound)

	f.SubmitErr = ErrUnavailable
	_, err = f.Submit(context.Background(), RunRequest{})
	assert.ErrorIs(t, err, ErrUnavailable)
}

func TestWaitStopsOnContext(t *testing.T) {
	f := &FakeRunner{PendingPolls: 1_000_000}
	id, err := f.Submit(context.Background(), RunRequest{LanguageID: 71, Source: "x", Cases: []TestCase{{}}})
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err = Wait(ctx, f, id, time.Millisecond)
	assert.True(t, errors.Is(err, context.DeadlineExceeded))
}
