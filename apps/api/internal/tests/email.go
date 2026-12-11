package tests

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/platform"
)

// SendInvitationArgs is the send_invitation job: email invitation
// InvitationID its link.
type SendInvitationArgs struct {
	CompanyID    uuid.UUID `json:"company_id"`
	InvitationID uuid.UUID `json:"invitation_id"`
}

// Kind is the job's stable name in river_job.kind.
func (SendInvitationArgs) Kind() string { return "send_invitation" }

// SendInvitationWorker runs send_invitation jobs in `app worker`.
type SendInvitationWorker struct {
	river.WorkerDefaults[SendInvitationArgs]
	Service *Service
	Mailer  platform.Mailer
}

// Timeout bounds one attempt; the SMTP exchange itself stops after 30 s.
func (w *SendInvitationWorker) Timeout(*river.Job[SendInvitationArgs]) time.Duration {
	return time.Minute
}

// Work sends one invitation email in the invitation's company scope.
func (w *SendInvitationWorker) Work(ctx context.Context, job *river.Job[SendInvitationArgs]) error {
	ctx = identity.WithCompany(ctx, identity.CompanyID(job.Args.CompanyID))
	return w.Service.SendInvitation(ctx, w.Mailer, InvitationID(job.Args.InvitationID))
}

// RegisterWorkers adds M4's job workers to the worker registry.
func RegisterWorkers(workers *river.Workers, svc *Service, mailer platform.Mailer) {
	river.AddWorker(workers, &SendInvitationWorker{Service: svc, Mailer: mailer})
}

// SendInvitation emails an invitation its link with the fixed template
// (FR-09) and marks it sent. Nothing is sent once the test has closed. A
// mail failure is recorded on the invitation and returned, so River
// retries; the last failure stays visible to the recruiter.
func (s *Service) SendInvitation(ctx context.Context, mailer platform.Mailer, id InvitationID) error {
	inv, err := s.repo.GetInvitation(ctx, id)
	if err != nil {
		return err
	}
	t, err := s.repo.GetTest(ctx, inv.TestID, false)
	if err != nil {
		return err
	}
	if computeStatus(t.stored, t.DeadlineAt, s.now()) != StatusOpen {
		slog.InfoContext(ctx, "invitation not sent: test is not open", "invitation_id", id.String())
		return nil
	}
	link := s.link(inv)
	if link == nil { // issued under an earlier INVITATION_KEY
		if inv, err = s.rekey(ctx, s.repo, inv); err != nil {
			return err
		}
		link = s.link(inv)
	}
	msg, err := invitationEmail(inv.Candidate, t, *link)
	if err != nil {
		return err
	}
	if err := mailer.Send(ctx, msg); err != nil {
		if recErr := s.repo.SetInvitationError(ctx, id, truncate(err.Error(), 500)); recErr != nil {
			slog.ErrorContext(ctx, "record invitation error", "invitation_id", id.String(), "err", recErr)
		}
		return fmt.Errorf("send invitation %s: %w", id, err)
	}
	return s.repo.MarkInvitationSent(ctx, id)
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// deadlineLayout renders the deadline in UTC, e.g.
// "Friday, 18 December 2026 at 17:00 UTC".
const deadlineLayout = "Monday, 2 January 2006 at 15:04 UTC"

var invitationHTML = template.Must(template.New("invitation").Parse(`<!doctype html>
<html><body style="font-family: system-ui, sans-serif; line-height: 1.5; color: #111;">
<p>Hello {{.Greeting}},</p>
<p>You are invited to take the test <strong>{{.Test}}</strong>.</p>
<p><a href="{{.Link}}" style="display: inline-block; padding: 10px 16px; background: #111; color: #fff; text-decoration: none; border-radius: 6px;">Start the test</a></p>
<p>Or open this link: <a href="{{.Link}}">{{.Link}}</a></p>
<p>The link works until <strong>{{.Deadline}}</strong>. It is personal: please do not share it.</p>
</body></html>
`))

// invitationEmail is the one fixed invitation template: test name,
// deadline and link.
func invitationEmail(c Candidate, t Test, link string) (platform.Message, error) {
	data := struct{ Greeting, Test, Link, Deadline string }{
		Greeting: "there", Test: t.Name, Link: link,
		Deadline: t.DeadlineAt.UTC().Format(deadlineLayout),
	}
	if c.Name != "" {
		data.Greeting = c.Name
	}
	var html bytes.Buffer
	if err := invitationHTML.Execute(&html, data); err != nil {
		return platform.Message{}, fmt.Errorf("render invitation email: %w", err)
	}
	text := strings.Join([]string{
		"Hello " + data.Greeting + ",",
		"",
		fmt.Sprintf("You are invited to take the test %q.", t.Name),
		"",
		"Open your personal link to start:",
		link,
		"",
		"The link works until " + data.Deadline + ". It is personal: please do not share it.",
		"",
	}, "\n")
	return platform.Message{
		To:      c.Email,
		Subject: "Invitation: " + t.Name,
		Text:    text,
		HTML:    html.String(),
	}, nil
}
