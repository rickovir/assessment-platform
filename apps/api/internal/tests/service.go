package tests

import (
	"context"
	"crypto/hmac"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/platform/apperr"
)

// Limits on what a recruiter may enter.
const (
	MaxNameLen          = 200
	MaxIntroLen         = 20000
	MaxModules          = 20
	MinTimeLimitSec     = 60
	MaxTimeLimitSec     = 86400
	DefaultPassingGrade = 50.0
	DefaultPageSize     = 50
	MaxPageSize         = 100
)

// Library is what M4 uses of M3: lock modules on publish, read a module's
// summary and the enabled languages. *library.Service implements it.
type Library interface {
	library.ModuleLocker
	GetModule(ctx context.Context, id library.ModuleID) (library.Module, error)
	Languages(ctx context.Context) ([]library.Language, error)
}

var _ Library = (*library.Service)(nil)

// Enqueuer inserts a River job in a transaction (platform.Jobs).
type Enqueuer interface {
	InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Options are the service's settings from platform.Config.
type Options struct {
	// WebBaseURL is where candidate links point: WebBaseURL/t/<token>.
	WebBaseURL string
	// InvitationKey signs invitation tokens.
	InvitationKey []byte
}

// Service holds M4's business rules. It never reads *gin.Context.
type Service struct {
	repo *Repository
	lib  Library
	jobs Enqueuer // nil: invitations cannot be sent
	opts Options
	now  func() time.Time
}

// NewService builds the service. jobs may be nil where nothing is sent
// (the worker, tests that never invite).
func NewService(repo *Repository, lib Library, jobs Enqueuer, opts Options) *Service {
	opts.WebBaseURL = strings.TrimRight(opts.WebBaseURL, "/")
	return &Service{repo: repo, lib: lib, jobs: jobs, opts: opts, now: time.Now}
}

var (
	errPublished = apperr.New(apperr.CodeConflict, "the test is published: only its name, introduction and deadline can change")
	errNotOpen   = apperr.New(apperr.CodeConflict, "publish the test before inviting candidates")
	errClosed    = apperr.New(apperr.CodeConflict, "the test is closed: move its deadline to reopen it")
)

func (s *Service) withStatus(t Test) Test {
	t.Status = computeStatus(t.stored, t.DeadlineAt, s.now())
	return t
}

// ---------- tests ----------

// ListTests returns one page of the company's tests, newest first.
func (s *Service) ListTests(ctx context.Context, f TestList) (TestPage, error) {
	if f.Status != "" && !f.Status.Valid() {
		return TestPage{}, apperr.Validation(map[string]string{"status": "must be one of: draft open closed"})
	}
	if f.Limit <= 0 {
		f.Limit = DefaultPageSize
	}
	f.Limit = min(f.Limit, MaxPageSize)
	want := f.Limit
	f.Limit++ // one extra row tells whether there is a next page
	now := s.now()
	items, err := s.repo.ListTests(ctx, listFilter{TestList: f, Now: now})
	if err != nil {
		return TestPage{}, err
	}
	page := TestPage{Items: items}
	if len(items) > want {
		page.Items = items[:want]
		next := page.Items[want-1].ID
		page.NextCursor = &next
	}
	for i := range page.Items {
		page.Items[i].Status = computeStatus(page.Items[i].stored, page.Items[i].DeadlineAt, now)
	}
	return page, nil
}

// CreateTest creates a draft test with its modules (FR-06).
func (s *Service) CreateTest(ctx context.Context, in CreateTest) (TestDetail, error) {
	fields := map[string]string{}
	t := Test{Name: strings.TrimSpace(in.Name), Intro: in.Intro, DeadlineAt: in.DeadlineAt, Sequential: in.Sequential}
	s.validateTest(t, true, fields)
	modules := s.resolveModules(ctx, in.Modules, fields)
	if len(fields) > 0 {
		return TestDetail{}, apperr.Validation(fields)
	}
	var createdBy *identity.UserID
	if p, err := identity.PrincipalFromContext(ctx); err == nil {
		createdBy = &p.UserID
	}
	var id TestID
	err := s.repo.InTx(ctx, func(r *Repository) error {
		created, err := r.CreateTest(ctx, t, createdBy)
		if err != nil {
			return err
		}
		id = created.ID
		return r.ReplaceTestModules(ctx, id, modules)
	})
	if err != nil {
		return TestDetail{}, err
	}
	return s.GetTest(ctx, id)
}

// GetTest returns a test with its modules and invitation counts.
func (s *Service) GetTest(ctx context.Context, id TestID) (TestDetail, error) {
	t, err := s.repo.GetTest(ctx, id, false)
	if err != nil {
		return TestDetail{}, err
	}
	modules, err := s.repo.ListTestModules(ctx, id)
	if err != nil {
		return TestDetail{}, err
	}
	for i, tm := range modules {
		m, err := s.lib.GetModule(ctx, tm.ModuleID)
		if err != nil {
			return TestDetail{}, err
		}
		modules[i].Module = summary(m)
	}
	counts, err := s.repo.CountInvitations(ctx, id)
	if err != nil {
		return TestDetail{}, err
	}
	t = s.withStatus(t)
	t.ModuleCount = len(modules)
	for _, n := range counts {
		t.InvitationCount += n
	}
	return TestDetail{Test: t, Modules: modules, Invitations: counts}, nil
}

func summary(m library.Module) ModuleSummary {
	return ModuleSummary{
		Name: m.Name, Type: m.Type, QuestionCount: m.QuestionCount, TotalTimeSec: m.TotalTimeSec,
		LockedAt: m.LockedAt, ArchivedAt: m.ArchivedAt,
	}
}

// UpdateTest edits a test. A published test only takes a new name,
// introduction or deadline; moving the deadline reopens a closed test.
func (s *Service) UpdateTest(ctx context.Context, id TestID, in UpdateTest) (TestDetail, error) {
	err := s.repo.InTx(ctx, func(r *Repository) error {
		t, err := r.GetTest(ctx, id, true)
		if err != nil {
			return err
		}
		if in.Sequential != nil && *in.Sequential != t.Sequential && t.Published() {
			return errPublished
		}
		if in.Name != nil {
			t.Name = strings.TrimSpace(*in.Name)
		}
		if in.Intro != nil {
			t.Intro = *in.Intro
		}
		if in.Sequential != nil {
			t.Sequential = *in.Sequential
		}
		deadlineChanged := in.DeadlineAt != nil && !in.DeadlineAt.Equal(t.DeadlineAt)
		if in.DeadlineAt != nil {
			t.DeadlineAt = *in.DeadlineAt
		}
		fields := map[string]string{}
		s.validateTest(t, deadlineChanged, fields)
		if len(fields) > 0 {
			return apperr.Validation(fields)
		}
		_, err = r.UpdateTest(ctx, t)
		return err
	})
	if err != nil {
		return TestDetail{}, err
	}
	return s.GetTest(ctx, id)
}

// SetModules replaces a draft's modules (FR-06).
func (s *Service) SetModules(ctx context.Context, id TestID, in SetModules) (TestDetail, error) {
	fields := map[string]string{}
	modules := s.resolveModules(ctx, in.Modules, fields)
	err := s.repo.InTx(ctx, func(r *Repository) error {
		t, err := r.GetTest(ctx, id, true)
		if err != nil {
			return err
		}
		if t.Published() {
			return errPublished
		}
		if len(fields) > 0 {
			return apperr.Validation(fields)
		}
		return r.ReplaceTestModules(ctx, id, modules)
	})
	if err != nil {
		return TestDetail{}, err
	}
	return s.GetTest(ctx, id)
}

// DeleteTest deletes a draft. Published tests are kept for their results.
func (s *Service) DeleteTest(ctx context.Context, id TestID) error {
	deleted, err := s.repo.DeleteDraftTest(ctx, id)
	if err != nil || deleted {
		return err
	}
	if _, err := s.repo.GetTest(ctx, id, false); err != nil {
		return err
	}
	return apperr.New(apperr.CodeConflict, "only a draft can be deleted")
}

// Publish opens a draft for invitations. It checks the test, then locks
// every module through M3 (each lock is idempotent and commits on its own,
// so a failed publish may leave some modules locked: harmless, they can be
// copied). A module that is not ready makes the whole publish fail with
// fields keyed modules.<n>.<M3's field>, e.g. modules.1.questions.2.
// Publishing a published test returns it unchanged.
func (s *Service) Publish(ctx context.Context, id TestID) (TestDetail, error) {
	t, err := s.repo.GetTest(ctx, id, false)
	if err != nil {
		return TestDetail{}, err
	}
	if t.Published() {
		return s.GetTest(ctx, id)
	}
	modules, err := s.repo.ListTestModules(ctx, id)
	if err != nil {
		return TestDetail{}, err
	}
	fields := map[string]string{}
	if len(modules) == 0 {
		fields["modules"] = "add at least one module"
	}
	if !t.DeadlineAt.After(s.now()) {
		fields["deadline_at"] = "must be in the future"
	}
	for i, tm := range modules {
		key := fmt.Sprintf("modules.%d", i+1)
		m, err := s.lib.GetModule(ctx, tm.ModuleID)
		if err != nil {
			return TestDetail{}, err
		}
		if m.Type == library.ModuleProgramming && len(tm.AllowedLanguageIDs) == 0 {
			fields[key+".allowed_language_ids"] = "choose at least one language"
		}
	}
	if len(fields) > 0 {
		return TestDetail{}, &apperr.Error{Code: apperr.CodeValidation, Message: "the test is not ready to publish", Fields: fields}
	}
	for i, tm := range modules {
		key := fmt.Sprintf("modules.%d", i+1)
		err := s.lib.LockModule(ctx, tm.ModuleID)
		var ae *apperr.Error
		switch {
		case err == nil:
		case errors.As(err, &ae) && len(ae.Fields) > 0:
			for k, v := range ae.Fields {
				fields[key+"."+k] = v
			}
		case errors.As(err, &ae) && (ae.Code == apperr.CodeConflict || ae.Code == apperr.CodeNotFound || ae.Code == apperr.CodeValidation):
			fields[key] = ae.Message
		default:
			return TestDetail{}, err
		}
	}
	if len(fields) > 0 {
		return TestDetail{}, &apperr.Error{Code: apperr.CodeValidation, Message: "some modules are not ready to publish", Fields: fields}
	}
	err = s.repo.InTx(ctx, func(r *Repository) error {
		if _, err := r.GetTest(ctx, id, true); err != nil {
			return err
		}
		// The modules must be the ones just locked: SetModules takes the
		// same row lock, so a change after the checks above shows here.
		now, err := r.ListTestModules(ctx, id)
		if err != nil {
			return err
		}
		if !sameModules(now, modules) {
			return apperr.New(apperr.CodeConflict, "the test's modules changed while publishing; publish again")
		}
		_, err = r.PublishTest(ctx, id)
		if apperr.Is(err, apperr.CodeNotFound) {
			return nil // published meanwhile
		}
		return err
	})
	if err != nil {
		return TestDetail{}, err
	}
	return s.GetTest(ctx, id)
}

func sameModules(a, b []TestModule) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ModuleID != b[i].ModuleID {
			return false
		}
	}
	return true
}

func (s *Service) validateTest(t Test, checkDeadline bool, fields map[string]string) {
	if n := utf8.RuneCountInString(t.Name); n < 1 || n > MaxNameLen {
		fields["name"] = fmt.Sprintf("must be 1 to %d characters", MaxNameLen)
	} else if strings.ContainsAny(t.Name, "\r\n") {
		fields["name"] = "must be one line"
	}
	if utf8.RuneCountInString(t.Intro) > MaxIntroLen {
		fields["intro"] = fmt.Sprintf("must be at most %d characters", MaxIntroLen)
	}
	switch {
	case t.DeadlineAt.IsZero():
		fields["deadline_at"] = "is required"
	case checkDeadline && !t.DeadlineAt.After(s.now()):
		fields["deadline_at"] = "must be in the future"
	}
}

// resolveModules checks each input module against the library and fills
// in the defaults. Problems go into fields keyed modules.<n>.<field>.
func (s *Service) resolveModules(ctx context.Context, in []TestModuleInput, fields map[string]string) []TestModule {
	if len(in) > MaxModules {
		fields["modules"] = fmt.Sprintf("at most %d modules", MaxModules)
		return nil
	}
	var enabled map[library.LanguageID]bool
	out := make([]TestModule, 0, len(in))
	seen := map[library.ModuleID]bool{}
	for i, mi := range in {
		key := fmt.Sprintf("modules.%d", i+1)
		mid := library.ModuleID(mi.ModuleID)
		m, err := s.lib.GetModule(ctx, mid)
		if err != nil {
			if apperr.Is(err, apperr.CodeNotFound) {
				fields[key+".module_id"] = "module not found"
				continue
			}
			fields[key+".module_id"] = "could not read the module"
			continue
		}
		if m.ArchivedAt != nil {
			fields[key+".module_id"] = "module is archived"
		}
		if seen[mid] {
			fields[key+".module_id"] = "module is already in the test"
		}
		seen[mid] = true

		tm := TestModule{ModuleID: mid, TimeLimitSec: mi.TimeLimitSec, PassingGrade: DefaultPassingGrade, Module: summary(m)}
		if tm.TimeLimitSec == 0 {
			tm.TimeLimitSec = m.TotalTimeSec
		}
		if tm.TimeLimitSec < MinTimeLimitSec || tm.TimeLimitSec > MaxTimeLimitSec {
			fields[key+".time_limit_sec"] = "must be between 60 seconds and 24 hours"
		}
		if mi.PassingGrade != nil {
			tm.PassingGrade = *mi.PassingGrade
		}
		if tm.PassingGrade < 0 || tm.PassingGrade > 100 {
			fields[key+".passing_grade"] = "must be a percentage from 0 to 100"
		}

		switch m.Type {
		case library.ModuleMCQ:
			tm.AllowedLanguageIDs = []library.LanguageID{}
			if mi.AllowedLanguageIDs != nil && len(*mi.AllowedLanguageIDs) > 0 {
				fields[key+".allowed_language_ids"] = "multiple-choice modules take no languages"
			}
		case library.ModuleProgramming:
			if enabled == nil {
				enabled, err = s.enabledLanguages(ctx)
				if err != nil {
					fields[key+".allowed_language_ids"] = "could not read the languages"
					continue
				}
			}
			tm.AllowedLanguageIDs = pickLanguages(mi.AllowedLanguageIDs, enabled, key, fields)
		}
		out = append(out, tm)
	}
	return out
}

func (s *Service) enabledLanguages(ctx context.Context) (map[library.LanguageID]bool, error) {
	langs, err := s.lib.Languages(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[library.LanguageID]bool, len(langs))
	for _, l := range langs {
		out[l.ID] = true
	}
	return out, nil
}

// pickLanguages returns the requested languages, de-duplicated in order, or
// every enabled language (ascending) when none were given.
func pickLanguages(req *[]library.LanguageID, enabled map[library.LanguageID]bool, key string, fields map[string]string) []library.LanguageID {
	if req == nil {
		out := make([]library.LanguageID, 0, len(enabled))
		for id := range enabled {
			out = append(out, id)
		}
		slices.Sort(out)
		return out
	}
	out := []library.LanguageID{}
	seen := map[library.LanguageID]bool{}
	for _, id := range *req {
		if !enabled[id] {
			fields[key+".allowed_language_ids"] = fmt.Sprintf("language %d is not available", id)
			continue
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	if len(*req) == 0 {
		fields[key+".allowed_language_ids"] = "choose at least one language"
	}
	return out
}

// ---------- invitations ----------

// ListInvitations returns one page of a test's invitations, newest first,
// each with its link.
func (s *Service) ListInvitations(ctx context.Context, testID TestID, f InvitationList) (InvitationPage, error) {
	if f.Status != "" && !f.Status.Valid() {
		return InvitationPage{}, apperr.Validation(map[string]string{"status": "must be one of: pending sent started completed"})
	}
	if _, err := s.repo.GetTest(ctx, testID, false); err != nil {
		return InvitationPage{}, err
	}
	if f.Limit <= 0 {
		f.Limit = DefaultPageSize
	}
	f.Limit = min(f.Limit, MaxPageSize)
	want := f.Limit
	f.Limit++
	items, err := s.repo.ListInvitations(ctx, testID, f)
	if err != nil {
		return InvitationPage{}, err
	}
	page := InvitationPage{Items: items}
	if len(items) > want {
		page.Items = items[:want]
		next := page.Items[want-1].ID
		page.NextCursor = &next
	}
	for i := range page.Items {
		page.Items[i].Link = s.link(page.Items[i])
	}
	return page, nil
}

// GetInvitation returns one invitation with its link.
func (s *Service) GetInvitation(ctx context.Context, id InvitationID) (Invitation, error) {
	inv, err := s.repo.GetInvitation(ctx, id)
	if err != nil {
		return Invitation{}, err
	}
	inv.Link = s.link(inv)
	return inv, nil
}

// Invite invites every address in the pasted text and CSV to an open test
// (FR-08): each gets a candidate row, an invitation with a fresh token and
// a queued send_invitation job, all in one transaction.
func (s *Service) Invite(ctx context.Context, testID TestID, in Invite) (InviteResult, error) {
	t, err := s.repo.GetTest(ctx, testID, false)
	if err != nil {
		return InviteResult{}, err
	}
	switch computeStatus(t.stored, t.DeadlineAt, s.now()) {
	case StatusDraft:
		return InviteResult{}, errNotOpen
	case StatusClosed:
		return InviteResult{}, errClosed
	}
	var rs recipients
	parsePasted(in.Emails, &rs)
	if in.CSV != "" {
		if err := parseCSV(in.CSV, &rs); err != nil {
			return InviteResult{}, apperr.Validation(map[string]string{"csv": "is not a valid CSV file: " + err.Error()})
		}
	}
	switch {
	case len(rs.list) == 0 && len(rs.skipped) == 0:
		return InviteResult{}, apperr.Validation(map[string]string{"emails": "enter at least one email address"})
	case len(rs.list) > MaxInvitesPerRequest:
		return InviteResult{}, apperr.Validation(map[string]string{
			"emails": fmt.Sprintf("at most %d addresses at a time (got %d)", MaxInvitesPerRequest, len(rs.list)),
		})
	}
	if s.jobs == nil {
		return InviteResult{}, apperr.New(apperr.CodeUnavailable, "email sending is not available")
	}
	cid, err := identity.CompanyFromContext(ctx)
	if err != nil {
		return InviteResult{}, err
	}

	result := InviteResult{Invited: []Invitation{}, Skipped: rs.skipped}
	err = s.repo.InTx(ctx, func(r *Repository) error {
		for _, rc := range rs.list {
			c, err := r.UpsertCandidate(ctx, rc.Email, rc.Name)
			if err != nil {
				return err
			}
			salt, err := newSalt()
			if err != nil {
				return err
			}
			inv, ok, err := r.CreateInvitation(ctx, testID, c, hashToken(deriveToken(s.opts.InvitationKey, salt)), salt)
			if err != nil {
				return err
			}
			if !ok {
				result.Skipped = append(result.Skipped, Skipped{Email: rc.Email, Reason: reasonInvited})
				continue
			}
			if err := s.enqueueSend(ctx, r, cid, inv.ID); err != nil {
				return err
			}
			inv.Link = s.link(inv)
			result.Invited = append(result.Invited, inv)
		}
		return nil
	})
	if err != nil {
		return InviteResult{}, err
	}
	if result.Skipped == nil {
		result.Skipped = []Skipped{}
	}
	return result, nil
}

// Resend queues the invitation email again with the same link (FR-09). A
// link issued under an earlier INVITATION_KEY is replaced first.
func (s *Service) Resend(ctx context.Context, id InvitationID) (Invitation, error) {
	if s.jobs == nil {
		return Invitation{}, apperr.New(apperr.CodeUnavailable, "email sending is not available")
	}
	cid, err := identity.CompanyFromContext(ctx)
	if err != nil {
		return Invitation{}, err
	}
	var inv Invitation
	err = s.repo.InTx(ctx, func(r *Repository) error {
		inv, err = r.GetInvitation(ctx, id)
		if err != nil {
			return err
		}
		t, err := r.GetTest(ctx, inv.TestID, false)
		if err != nil {
			return err
		}
		if computeStatus(t.stored, t.DeadlineAt, s.now()) == StatusClosed {
			return errClosed
		}
		if inv.Status == InvitationCompleted {
			return apperr.New(apperr.CodeConflict, "the candidate has already finished the test")
		}
		if s.link(inv) == nil {
			if inv, err = s.rekey(ctx, r, inv); err != nil {
				return err
			}
		}
		return s.enqueueSend(ctx, r, cid, inv.ID)
	})
	if err != nil {
		return Invitation{}, err
	}
	inv.Link = s.link(inv)
	return inv, nil
}

func (s *Service) enqueueSend(ctx context.Context, r *Repository, cid identity.CompanyID, id InvitationID) error {
	_, err := s.jobs.InsertTx(ctx, r.Tx(), SendInvitationArgs{CompanyID: cid.UUID(), InvitationID: id.UUID()}, nil)
	if err != nil {
		return fmt.Errorf("enqueue send_invitation: %w", err)
	}
	return nil
}

// rekey gives an invitation a new token (and so a new link).
func (s *Service) rekey(ctx context.Context, r *Repository, inv Invitation) (Invitation, error) {
	salt, err := newSalt()
	if err != nil {
		return Invitation{}, err
	}
	hash := hashToken(deriveToken(s.opts.InvitationKey, salt))
	if err := r.SetInvitationToken(ctx, inv.ID, hash, salt); err != nil {
		return Invitation{}, err
	}
	inv.tokenHash, inv.tokenSalt = hash, salt
	return inv, nil
}

// link rebuilds an invitation's personal link, or nil when its token was
// made with another key.
func (s *Service) link(inv Invitation) *string {
	if len(inv.tokenSalt) == 0 {
		return nil
	}
	token := deriveToken(s.opts.InvitationKey, inv.tokenSalt)
	if !hmac.Equal(hashToken(token), inv.tokenHash) {
		return nil
	}
	l := s.opts.WebBaseURL + "/t/" + token
	return &l
}
