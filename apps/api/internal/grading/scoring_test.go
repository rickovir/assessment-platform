package grading

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRound2(t *testing.T) {
	cases := []struct {
		in, want float64
	}{
		{0, 0},
		{1, 1},
		{12.344, 12.34},
		{12.345, 12.35}, // half away from zero
		{12.355, 12.36},
		{1.005, 1.01}, // binary 1.00499999… still rounds up as written
		{2.675, 2.68}, // binary 2.67499999…
		{66.66666, 66.67},
		{33.33333, 33.33},
		{-12.345, -12.35}, // away from zero below zero too
		{-0.001, 0},       // no negative zero
		{99.995, 100},
		{0.1 + 0.2, 0.3},
	}
	for _, c := range cases {
		got := Round2(c.in)
		assert.Equalf(t, c.want, got, "Round2(%v)", c.in)
		assert.Falsef(t, math.Signbit(got) && got == 0, "Round2(%v) is negative zero", c.in)
	}
}

func TestScoreModule(t *testing.T) {
	cases := []struct {
		name                    string
		earned, possible, grade float64
		want                    ModuleScore
	}{
		{"all correct", 10, 10, 70, ModuleScore{Earned: 10, Possible: 10, Percent: 100, Passed: true}},
		{"nothing", 0, 10, 70, ModuleScore{Earned: 0, Possible: 10, Percent: 0, Passed: false}},
		{"exactly the grade passes", 7, 10, 70, ModuleScore{Earned: 7, Possible: 10, Percent: 70, Passed: true}},
		{"just below the grade fails", 6.99, 10, 70, ModuleScore{Earned: 6.99, Possible: 10, Percent: 69.9, Passed: false}},
		{"two thirds rounds down", 2, 3, 0, ModuleScore{Earned: 2, Possible: 3, Percent: 66.67, Passed: true}},
		{"one third", 1, 3, 33.33, ModuleScore{Earned: 1, Possible: 3, Percent: 33.33, Passed: true}},
		{"one third misses 33.34", 1, 3, 33.34, ModuleScore{Earned: 1, Possible: 3, Percent: 33.33, Passed: false}},
		// 139.99 / 200 = 69.995 %: shows as 70.00 and passes a 70 % grade.
		{"rounded percent decides pass", 139.99, 200, 70, ModuleScore{Earned: 139.99, Possible: 200, Percent: 70, Passed: true}},
		// 139.98 / 200 = 69.99 %
		{"a cent below still fails", 139.98, 200, 70, ModuleScore{Earned: 139.98, Possible: 200, Percent: 69.99, Passed: false}},
		{"weights with cents", 2.5, 7.5, 30, ModuleScore{Earned: 2.5, Possible: 7.5, Percent: 33.33, Passed: true}},
		{"negative points clamp to 0", -3, 10, 0, ModuleScore{Earned: 0, Possible: 10, Percent: 0, Passed: true}},
		{"earned above possible clamps", 12, 10, 100, ModuleScore{Earned: 10, Possible: 10, Percent: 100, Passed: true}},
		{"nothing possible, grade 0", 0, 0, 0, ModuleScore{Percent: 0, Passed: true}},
		{"nothing possible, grade 50", 0, 0, 50, ModuleScore{Percent: 0, Passed: false}},
		{"float noise in sums", 0.1 + 0.2, 0.3, 100, ModuleScore{Earned: 0.3, Possible: 0.3, Percent: 100, Passed: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, ScoreModule(c.earned, c.possible, c.grade))
		})
	}
}

func TestScoreTest(t *testing.T) {
	pass := func(e, p float64) ModuleScore { return ScoreModule(e, p, 0) }
	cases := []struct {
		name    string
		modules []ModuleScore
		want    TestScore
	}{
		{"no modules", nil, TestScore{}},
		{"one module", []ModuleScore{pass(8, 10)}, TestScore{Earned: 8, Possible: 10, Percent: 80, Passed: true}},
		// 100 % of 10 points and 0 % of 30 points: weighted 25 %, not 50 %.
		{"weighted by points possible", []ModuleScore{pass(10, 10), pass(0, 30)},
			TestScore{Earned: 10, Possible: 40, Percent: 25, Passed: true}},
		{"rounding of the weighted average", []ModuleScore{pass(1, 3), pass(1, 3), pass(1, 3)},
			TestScore{Earned: 3, Possible: 9, Percent: 33.33, Passed: true}},
		{"half a cent rounds up", []ModuleScore{pass(1, 8), pass(0, 0)},
			TestScore{Earned: 1, Possible: 8, Percent: 12.5, Passed: true}},
		{"one failed module fails the test", []ModuleScore{ScoreModule(10, 10, 70), ScoreModule(6, 10, 70)},
			TestScore{Earned: 16, Possible: 20, Percent: 80, Passed: false}},
		{"every module passes", []ModuleScore{ScoreModule(7, 10, 70), ScoreModule(40, 50, 80)},
			TestScore{Earned: 47, Possible: 60, Percent: 78.33, Passed: true}},
		{"a module with nothing possible adds no weight", []ModuleScore{pass(5, 10), pass(0, 0)},
			TestScore{Earned: 5, Possible: 10, Percent: 50, Passed: true}},
		{"clamped negative module", []ModuleScore{pass(-4, 10), pass(10, 10)},
			TestScore{Earned: 10, Possible: 20, Percent: 50, Passed: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, ScoreTest(c.modules))
		})
	}
}
