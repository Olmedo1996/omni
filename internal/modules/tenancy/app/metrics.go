package app

import (
	"context"
	"errors"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
)

var meter = otel.Meter("github.com/Olmedo1996/omni/internal/modules/tenancy")

func counter(name, desc string) metric.Int64Counter {
	c, _ := meter.Int64Counter(name, metric.WithDescription(desc))
	return c
}

// Counters of spec 0004 §10. OTel names; Prometheus adds _total.
var (
	tenantsCreatedTotal = counter("omni.tenancy.tenants_created", "Companies created by origin.")
)

func count(ctx context.Context, c metric.Int64Counter, attrs ...attribute.KeyValue) {
	c.Add(ctx, 1, metric.WithAttributes(attrs...))
}

// errorCode is a short name of an error for logs and metrics.
func errorCode(err error) string {
	var ve *domain.ValidationError
	var rl *domain.RateLimitedError
	switch {
	case errors.As(err, &ve):
		return "invalid"
	case errors.As(err, &rl):
		return "rate_limited"
	}
	for _, c := range []struct {
		err  error
		code string
	}{
		{domain.ErrUnauthenticated, "unauthorized"}, {domain.ErrForbidden, "forbidden"}, {domain.ErrNoActiveTenant, "no_active_tenant"}, {domain.ErrNotFound, "not_found"},
		{domain.ErrLastAdmin, "last_admin"}, {domain.ErrVersionConflict, "version_conflict"},
		{domain.ErrAlreadyMember, "already_member"}, {domain.ErrInvitationPending, "invitation_pending"},
		{domain.ErrInvitationNotPending, "invitation_not_pending"}, {domain.ErrInvalidToken, "invalid_token"},
		{domain.ErrEmailMismatch, "email_mismatch"}, {domain.ErrAccountExists, "account_exists"},
		{domain.ErrTenantCreationDisabled, "disabled"}, {domain.ErrEmailNotVerified, "email_not_verified"},
		{domain.ErrInvalidSetupCode, "invalid_setup_code"}, {domain.ErrSetupDone, "setup_done"},
	} {
		if errors.Is(err, c.err) {
			return c.code
		}
	}
	return "error"
}

var lastAdminRejectionsTotal = counter("omni.tenancy.last_admin_rejections", "Changes rejected because they left no admin.")

var invitationsTotal = counter("omni.tenancy.invitations", "Invitation events.")

var healthAlertsTotal = counter("omni.tenancy.health_alert_emails", "Health alert emails by kind and result (spec 0023).")
