package grading

import "math"

// Scoring rules (main tab, Module types, Scoring rules). Pure functions:
//
//   - Module score % = points earned / points possible × 100.
//   - Pass = module score % ≥ the test module's passing grade.
//   - Test score = average of module score % values, weighted by each
//     module's points possible (so it equals total earned / total possible).
//   - A candidate passes the test when every module passes.
//
// Rounding: points and percentages are rounded to 2 decimal places, half
// away from zero (12.345 → 12.35). Pass compares the rounded percentage, so
// what a recruiter sees decides it: 69.995 % shows as 70.00 % and passes a
// 70 % grade. Earned points are clamped to [0, possible], so negative
// points for wrong answers never take a module below 0 %.

// Round2 rounds x to 2 decimal places, half away from zero. It first drops
// binary noise below 1e-6 of a cent, so 1.005 rounds to 1.01 as written.
func Round2(x float64) float64 {
	v := math.Round(x*100*1e6) / 1e6
	r := math.Round(v) / 100
	if r == 0 {
		return 0 // no negative zero
	}
	return r
}

// ModuleScore is one module's result.
type ModuleScore struct {
	Earned   float64 `json:"earned"`
	Possible float64 `json:"possible"`
	Percent  float64 `json:"percent"`
	Passed   bool    `json:"passed"`
}

// ScoreModule scores a module from the points its answers earned, the
// points possible (the sum of its questions' max scores) and the test
// module's passing grade in percent. A module with nothing possible scores
// 0 % and passes only a 0 % grade.
func ScoreModule(earned, possible, passingGrade float64) ModuleScore {
	possible = Round2(max(possible, 0))
	earned = Round2(min(max(earned, 0), possible))
	pct := 0.0
	if possible > 0 {
		pct = Round2(earned / possible * 100)
	}
	return ModuleScore{Earned: earned, Possible: possible, Percent: pct, Passed: pct >= Round2(passingGrade)}
}

// TestScore is the result of a whole test.
type TestScore struct {
	Earned   float64 `json:"earned"`
	Possible float64 `json:"possible"`
	Percent  float64 `json:"percent"`
	Passed   bool    `json:"passed"`
}

// ScoreTest combines module scores: the percentage is weighted by points
// possible, and the test passes when every module passes. No modules means
// 0 % and not passed.
func ScoreTest(modules []ModuleScore) TestScore {
	if len(modules) == 0 {
		return TestScore{}
	}
	var t TestScore
	t.Passed = true
	for _, m := range modules {
		t.Earned += m.Earned
		t.Possible += m.Possible
		t.Passed = t.Passed && m.Passed
	}
	t.Earned, t.Possible = Round2(t.Earned), Round2(t.Possible)
	if t.Possible > 0 {
		t.Percent = Round2(t.Earned / t.Possible * 100)
	}
	return t
}
