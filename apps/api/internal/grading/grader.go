package grading

import (
	"context"
	"fmt"

	"github.com/assessment-platform/api/internal/library"
)

// Grader scores answers of one module type (main tab, Grader interface).
// Grade returns the points for one answer; an asynchronous grader returns
// pending=true while its result is not ready. Essay and weighted-score
// graders (phase 1b) add an implementation and a registry entry.
type Grader interface {
	Type() library.ModuleType
	Grade(ctx context.Context, q library.GradingQuestion, a Answer) (points float64, pending bool, err error)
}

// Registry picks the Grader for a question's module type.
type Registry struct {
	graders map[library.ModuleType]Grader
}

// NewRegistry builds a registry; a later grader of the same type wins.
func NewRegistry(graders ...Grader) *Registry {
	r := &Registry{graders: map[library.ModuleType]Grader{}}
	for _, g := range graders {
		r.graders[g.Type()] = g
	}
	return r
}

// DefaultRegistry is MVP v0's graders: multiple choice, and programming
// read from subs.
func DefaultRegistry(subs Submissions) *Registry {
	return NewRegistry(MCQGrader{}, ProgrammingGrader{Submissions: subs})
}

// For returns the grader of type t.
func (r *Registry) For(t library.ModuleType) (Grader, error) {
	g, ok := r.graders[t]
	if !ok {
		return nil, fmt.Errorf("grading: no grader for module type %q", t)
	}
	return g, nil
}

// Grade grades a with the grader of q's module type.
func (r *Registry) Grade(ctx context.Context, q library.GradingQuestion, a Answer) (float64, bool, error) {
	g, err := r.For(q.Type)
	if err != nil {
		return 0, false, err
	}
	return g.Grade(ctx, q, a)
}
