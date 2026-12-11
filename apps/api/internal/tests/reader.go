package tests

import (
	"context"

	"github.com/assessment-platform/api/internal/platform/apperr"
)

// InvitationResolver turns a candidate's link into their invitation (M5).
// It is the one unscoped read: the candidate has no company until the
// token names one, so M5 scopes its requests with
// identity.WithCompany(inv.CompanyID).
type InvitationResolver interface {
	// ByToken returns not_found for an unknown token or a test that is not
	// published, and forbidden once the test's deadline has passed (the
	// link stops working).
	ByToken(ctx context.Context, token string) (ResolvedInvitation, error)
}

// InvitationProgress lets M5 record a candidate's progress on the
// invitations table, which M4 owns. Both calls are company-scoped and
// idempotent: a later state is never moved back.
type InvitationProgress interface {
	MarkStarted(ctx context.Context, id InvitationID) error
	MarkCompleted(ctx context.Context, id InvitationID) error
}

// TestReader gives M5 a test's configuration. Company-scoped.
type TestReader interface {
	Test(ctx context.Context, id TestID) (TestConfig, error)
}

var (
	_ InvitationResolver = (*Service)(nil)
	_ InvitationProgress = (*Service)(nil)
	_ TestReader         = (*Service)(nil)
)

var errInvitationNotFound = apperr.New(apperr.CodeNotFound, "invitation not found")

// ByToken implements InvitationResolver.
func (s *Service) ByToken(ctx context.Context, token string) (ResolvedInvitation, error) {
	if !wellFormedToken(token) {
		return ResolvedInvitation{}, errInvitationNotFound
	}
	found, err := s.repo.InvitationByTokenHash(ctx, hashToken(token))
	if apperr.Is(err, apperr.CodeNotFound) {
		return ResolvedInvitation{}, errInvitationNotFound
	}
	if err != nil {
		return ResolvedInvitation{}, err
	}
	inv := found.Invitation
	switch computeStatus(found.TestStatus, inv.DeadlineAt, s.now()) {
	case StatusDraft:
		return ResolvedInvitation{}, errInvitationNotFound
	case StatusClosed:
		return ResolvedInvitation{}, apperr.New(apperr.CodeForbidden,
			"this test closed on "+inv.DeadlineAt.UTC().Format(deadlineLayout))
	}
	return inv, nil
}

// MarkStarted implements InvitationProgress.
func (s *Service) MarkStarted(ctx context.Context, id InvitationID) error {
	changed, err := s.repo.MarkInvitationStarted(ctx, id)
	if err != nil || changed {
		return err
	}
	_, err = s.repo.GetInvitation(ctx, id) // not_found, or already further along
	return err
}

// MarkCompleted implements InvitationProgress.
func (s *Service) MarkCompleted(ctx context.Context, id InvitationID) error {
	changed, err := s.repo.MarkInvitationCompleted(ctx, id)
	if err != nil || changed {
		return err
	}
	_, err = s.repo.GetInvitation(ctx, id)
	return err
}

// Test implements TestReader.
func (s *Service) Test(ctx context.Context, id TestID) (TestConfig, error) {
	t, err := s.repo.GetTest(ctx, id, false)
	if err != nil {
		return TestConfig{}, err
	}
	modules, err := s.repo.ListTestModules(ctx, id)
	if err != nil {
		return TestConfig{}, err
	}
	cfg := TestConfig{
		ID: t.ID, Name: t.Name, Intro: t.Intro, DeadlineAt: t.DeadlineAt, Sequential: t.Sequential,
		Status:  computeStatus(t.stored, t.DeadlineAt, s.now()),
		Modules: make([]ModuleConfig, len(modules)),
	}
	for i, m := range modules {
		cfg.Modules[i] = ModuleConfig{
			ID: m.ID, ModuleID: m.ModuleID, Position: m.Position, TimeLimitSec: m.TimeLimitSec,
			PassingGrade: m.PassingGrade, AllowedLanguageIDs: m.AllowedLanguageIDs,
		}
	}
	return cfg, nil
}
