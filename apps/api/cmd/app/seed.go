package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/platform"
)

const seedUsage = `usage: app seed company --name NAME --admin-email EMAIL [--admin-name NAME] [--slug SLUG]
  Creates a company and its first recruiter in one transaction.
  The password comes from SEED_PASSWORD, or --password, or is generated and printed once`

// seed implements `app seed company`.
func seed(ctx context.Context, cfg platform.Config, args []string, out io.Writer) error {
	if len(args) == 0 || args[0] != "company" {
		return errors.New(seedUsage)
	}
	fs := flag.NewFlagSet("seed company", flag.ContinueOnError)
	fs.SetOutput(out)
	in := identity.SeedInput{}
	fs.StringVar(&in.CompanyName, "name", "", "company name (required)")
	fs.StringVar(&in.CompanySlug, "slug", "", "company slug (default: from the name)")
	fs.StringVar(&in.AdminEmail, "admin-email", "", "first recruiter's email (required)")
	fs.StringVar(&in.AdminName, "admin-name", "", "first recruiter's name")
	fs.StringVar(&in.Password, "password", os.Getenv("SEED_PASSWORD"), "first recruiter's password (default: $SEED_PASSWORD, else generated)")
	if err := fs.Parse(args[1:]); err != nil {
		return fmt.Errorf("%w\n%s", err, seedUsage)
	}
	if in.CompanyName == "" || in.AdminEmail == "" {
		return errors.New(seedUsage)
	}
	generated := in.Password == ""

	db, err := platform.OpenDB(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	svc, err := identity.NewService(identity.NewRepository(db), cfg)
	if err != nil {
		return err
	}
	company, user, password, err := svc.SeedCompany(ctx, in)
	if err != nil {
		return fmt.Errorf("seed company: %w", err)
	}
	fmt.Fprintf(out, "company  %s  slug=%s  id=%s\n", company.Name, company.Slug, company.ID)
	fmt.Fprintf(out, "recruiter  %s  id=%s\n", user.Email, user.ID)
	if generated {
		fmt.Fprintf(out, "password  %s  (shown once; store it now)\n", password)
	}
	return nil
}
