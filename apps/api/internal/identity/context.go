package identity

import (
	"context"

	"github.com/assessment-platform/api/internal/platform/apperr"
)

// Principal is the authenticated caller, taken from a verified access token.
type Principal struct {
	UserID    UserID
	CompanyID CompanyID
}

type principalKey struct{}

type companyKey struct{}

// WithPrincipal returns ctx carrying p and p's company. RequireRecruiter
// calls it; tests may too.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	ctx = context.WithValue(ctx, principalKey{}, p)
	return WithCompany(ctx, p.CompanyID)
}

// WithCompany returns ctx scoped to company id. Background jobs, which have
// no request, call it with the company stored on the row they work on.
func WithCompany(ctx context.Context, id CompanyID) context.Context {
	return context.WithValue(ctx, companyKey{}, id)
}

// CompanyFromContext returns the company every query of this request must
// filter on. It comes from the verified token, never from the request body.
// Without one it returns an unauthorized error, so a repository called
// outside RequireRecruiter fails closed.
func CompanyFromContext(ctx context.Context) (CompanyID, error) {
	id, ok := ctx.Value(companyKey{}).(CompanyID)
	if !ok || id == (CompanyID{}) {
		return CompanyID{}, apperr.New(apperr.CodeUnauthorized, "no company in request context")
	}
	return id, nil
}

// PrincipalFromContext returns the signed-in recruiter.
func PrincipalFromContext(ctx context.Context) (Principal, error) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	if !ok || p.UserID == (UserID{}) {
		return Principal{}, apperr.New(apperr.CodeUnauthorized, "not signed in")
	}
	return p, nil
}
