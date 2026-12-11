package library

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/assessment-platform/api/internal/execution"
	"github.com/assessment-platform/api/internal/platform/apperr"
)

var (
	testSlugs = map[string]Language{"python": {ID: 1, Slug: "python"}}
	testIDs   = map[LanguageID]Language{1: {ID: 1, Slug: "python"}}
)

func p[T any](v T) *T { return &v }

func fieldsOf(t *testing.T, err error) map[string]string {
	t.Helper()
	var ae *apperr.Error
	require.ErrorAs(t, err, &ae)
	require.Equal(t, apperr.CodeValidation, ae.Code)
	return ae.Fields
}

func TestApplyQuestionResetsVerifyOnlyForRunFields(t *testing.T) {
	q := Question{Type: ModuleProgramming, CompareMode: CompareTrimmed, ReferenceSource: "print(1)"}
	changed, err := applyQuestion(&q, QuestionInput{Body: p("new text"), StarterCode: &map[string]string{"python": "x"}}, testSlugs, testIDs)
	require.NoError(t, err)
	assert.False(t, changed, "text and starter code do not affect Verify")

	changed, err = applyQuestion(&q, QuestionInput{ReferenceSource: p("print(1)")}, testSlugs, testIDs)
	require.NoError(t, err)
	assert.False(t, changed, "same source")

	for name, in := range map[string]QuestionInput{
		"source":   {ReferenceSource: p("print(2)")},
		"language": {ReferenceLanguageID: p(LanguageID(1))},
		"compare":  {CompareMode: p(CompareExact)},
		"cpu":      {CPUTimeMs: p(5000)},
		"memory":   {MemoryKB: p(128 * 1024)},
	} {
		changed, err := applyQuestion(&q, in, testSlugs, testIDs)
		require.NoError(t, err, name)
		assert.True(t, changed, name)
	}

	changed, err = applyQuestion(&q, QuestionInput{CPUTimeMs: p(0), MemoryKB: p(0)}, testSlugs, testIDs)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Nil(t, q.CPUTimeMs, "0 clears the override")
	assert.Nil(t, q.MemoryKB)
}

func TestApplyQuestionValidates(t *testing.T) {
	prog := Question{Type: ModuleProgramming}
	_, err := applyQuestion(&prog, QuestionInput{
		CPUTimeMs: p(20000), MemoryKB: p(1024), CompareMode: p(CompareMode("fuzzy")),
		ReferenceLanguageID: p(LanguageID(99)), StarterCode: &map[string]string{"cobol": "x"},
		Options: &[]OptionInput{{Body: "a"}}, MaxScore: p(3.0), ImageURL: p("javascript:alert(1)"),
	}, testSlugs, testIDs)
	f := fieldsOf(t, err)
	for _, k := range []string{"cpu_time_ms", "memory_kb", "compare_mode", "reference_language_id", "starter_code.cobol", "options", "max_score", "image_url"} {
		assert.Contains(t, f, k)
	}

	mcq := Question{Type: ModuleMCQ}
	_, err = applyQuestion(&mcq, QuestionInput{
		Options:         &[]OptionInput{{Body: "a", IsCorrect: true}, {Body: "b", IsCorrect: true}, {Body: " "}},
		ReferenceSource: p("x"),
	}, testSlugs, testIDs)
	f = fieldsOf(t, err)
	assert.Equal(t, "exactly one option is correct", f["options"])
	assert.Contains(t, f, "options.2.body")
	assert.Equal(t, "only for programming questions", f["reference_source"])

	six := make([]OptionInput, 6)
	for i := range six {
		six[i] = OptionInput{Body: "x"}
	}
	_, err = applyQuestion(&mcq, QuestionInput{Options: &six}, testSlugs, testIDs)
	assert.Contains(t, fieldsOf(t, err)["options"], "at most 5")
}

func TestProblems(t *testing.T) {
	m := Module{Type: ModuleProgramming}
	assert.Equal(t, map[string]string{"questions": "add at least one question"}, Problems(m, nil))
	ready := Question{Body: "x", TestCases: []TestCase{{}}, Verification: Verification{Status: VerifyPassed}}
	assert.Empty(t, Problems(m, []Question{ready}))
	unverified := ready
	unverified.Verification.Status = VerifyFailed
	assert.Equal(t, map[string]string{"questions.2": "the reference solution has not passed Verify"},
		Problems(m, []Question{ready, unverified}))

	mm := Module{Type: ModuleMCQ}
	assert.Contains(t, Problems(mm, []Question{{Body: "x", Options: []Option{{IsCorrect: true}}}})["questions.1"], "2 to 5")
	assert.Empty(t, Problems(mm, []Question{{Body: "x", Options: []Option{{IsCorrect: true}, {}}}}))
}

func TestNormalizeTagsAndLimits(t *testing.T) {
	assert.Equal(t, []string{"go", "sql"}, normalizeTags([]string{" Go", "", "go", "SQL "}))
	assert.Equal(t, execution.Limits{}, GradingQuestion{}.RunLimits(), "zero keeps M2's defaults")
	assert.Equal(t, execution.Limits{CPUTime: 1500 * time.Millisecond, MemoryKB: 4096},
		GradingQuestion{CPUTimeMs: 1500, MemoryKB: 4096}.RunLimits())
	assert.Equal(t, execution.CompareExact, GradingQuestion{CompareMode: CompareExact}.RunCompare())
	assert.Equal(t, execution.CompareTrimmed, GradingQuestion{}.RunCompare())
}
