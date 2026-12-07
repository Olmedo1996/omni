package app

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// SetupInput is the first admin and company of an installation (POST /setup).
type SetupInput struct {
	Code        string
	Email       string
	DisplayName string
	Password    string
	TenantName  string
	// TimeZone defaults to UTC; Locale (from Accept-Language) is the language of the
	// admin and the company.
	TimeZone *string
	Locale   string
	IP       netip.Addr
}

func (s *Service) setupDone(ctx context.Context) (bool, error) {
	var done bool
	err := s.d.Tx.WithoutTenant(ctx, "tenancy.setup_status", func(ctx context.Context) error {
		var err error
		done, err = s.d.Installation.Done(ctx)
		return err
	})
	return done, err
}

// SetupAvailable reports whether /setup still works (no company was ever created).
func (s *Service) SetupAvailable(ctx context.Context) (bool, error) {
	done, err := s.setupDone(ctx)
	return !done, err
}

// LogSetupCodeIfPending writes the installation code and the /setup URL in a warning
// when the installation is not configured: the only log line with the code.
func (s *Service) LogSetupCodeIfPending(ctx context.Context) error {
	done, err := s.setupDone(ctx)
	if err != nil || done {
		return err
	}
	s.d.Logger.WarnContext(ctx, "installation not configured: open the setup page with this code",
		slog.String("setup_url", s.d.PublicURL+"/setup"), slog.String("setup_code", domain.SetupCode(s.d.SetupSecret)))
	return nil
}

// Setup creates the first admin and company of an installation (spec 0004 §4 "/setup"):
// the code from the startup log proves access to the server. In one transaction of the
// new company it marks the installation configured (only one of concurrent setups gets
// the row), creates the confirmed user (an existing email fails: /setup never claims an
// account, there is no proof of the inbox), the company and the admin membership. It
// opens no session.
//
// Errors: *domain.RateLimitedError, domain.ErrInvalidSetupCode, domain.ErrSetupDone,
// domain.ErrAccountExists, *domain.ValidationError, domain.ErrBusy.
func (s *Service) Setup(ctx context.Context, in SetupInput) error {
	tid, uid, err := s.setup(ctx, in)
	s.securityEvent(ctx, Event{Name: "installation.setup_completed", Result: result(err), TenantID: tid, Target: uid, IPKey: IPKey(s.d.LogKey, in.IP)})
	if err == nil {
		count(ctx, tenantsCreatedTotal, attribute.String("via", "setup"))
	}
	return err
}

func (s *Service) setup(ctx context.Context, in SetupInput) (tid, uid uuid.UUID, err error) {
	if err := s.limit(ctx, [2]string{PolicySetupIP, ipValue(in.IP)}); err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	if !domain.CheckSetupCode(s.d.SetupSecret, in.Code) {
		return uuid.Nil, uuid.Nil, domain.ErrInvalidSetupCode
	}
	// Cheap answer before hashing the password; the transaction decides.
	switch done, err := s.setupDone(ctx); {
	case err != nil:
		return uuid.Nil, uuid.Nil, err
	case done:
		return uuid.Nil, uuid.Nil, domain.ErrSetupDone
	}
	locale := in.Locale
	if domain.ValidateLocale("locale", locale) != nil {
		locale = domain.LocaleES
	}
	tz := domain.DefaultTimeZone
	if in.TimeZone != nil {
		tz = *in.TimeZone
	}
	name, nameErr := domain.NormalizeTenantName("tenant_name", in.TenantName)
	if err := domain.Collect(nameErr, domain.ValidateTimeZone("time_zone", tz)); err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	p, err := s.d.Identity.PreparePassword(ctx, in.Email, in.Password)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	t := Tenant{ID: s.d.IDs.New(), Settings: domain.Settings{Name: name, DefaultLocale: locale, TimeZone: tz}}
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t.ID), func(ctx context.Context) error {
		now := s.now()
		ok, err := s.d.Installation.CompleteSetup(ctx, now)
		switch {
		case err != nil:
			return err
		case !ok:
			return domain.ErrSetupDone
		}
		uid, err = s.d.Identity.CreateUserTx(ctx, NewUser{Email: in.Email, DisplayName: in.DisplayName, Locale: locale, TimeZone: tz}, p)
		if err != nil {
			return err
		}
		return s.insertTenantWithAdmin(ctx, t, uid, nil, now)
	})
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	return t.ID, uid, nil
}

// ErrAdminNotFound is returned when omni tenant create names a user that does not exist.
var ErrAdminNotFound = errors.New("tenancy: no user with that email (create the account first, or invite them later)")

// CLIInput is a company created with omni tenant create.
type CLIInput struct {
	Name       string
	AdminEmail string
	Locale     *string
	TimeZone   *string
}

// CreateTenantCLI creates a company whose admin is an existing user, and marks the
// installation configured (omni tenant create). The user is looked up in the same
// transaction; if absent, nothing is created.
//
// Errors: ErrAdminNotFound, *domain.ValidationError.
func (s *Service) CreateTenantCLI(ctx context.Context, in CLIInput) (uuid.UUID, error) {
	settings, err := domain.Settings{DefaultLocale: domain.LocaleES, TimeZone: domain.DefaultTimeZone}.Apply(domain.SettingsChange{
		Name: &in.Name, DefaultLocale: in.Locale, TimeZone: in.TimeZone,
	})
	if err != nil {
		return uuid.Nil, err
	}
	email, err := domain.NormalizeEmail(in.AdminEmail)
	if err != nil {
		return uuid.Nil, err
	}
	t := Tenant{ID: s.d.IDs.New(), Settings: settings}
	var uid uuid.UUID
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, t.ID), func(ctx context.Context) error {
		var ok bool
		uid, ok, err = s.d.Identity.UserIDByEmailTx(ctx, email)
		switch {
		case err != nil:
			return err
		case !ok:
			return ErrAdminNotFound
		}
		return s.insertTenantWithAdmin(ctx, t, uid, nil, s.now())
	})
	if err != nil {
		return uuid.Nil, err
	}
	s.securityEvent(ctx, Event{Name: "tenant.created", Result: "ok", TenantID: t.ID, Target: uid})
	count(ctx, tenantsCreatedTotal, attribute.String("via", "cli"))
	return t.ID, nil
}

// DevTenantID is the fixed id of the development company.
var DevTenantID = uuid.MustParse("00000000-0000-7000-8000-00000000de00")

// DevTenantName is the name of the development company.
const DevTenantName = "Empresa demo"

// EnsureDevTenant makes the development user admin of the development company and marks
// the installation configured (APP_ENV=development only; idempotent).
func (s *Service) EnsureDevTenant(ctx context.Context, devUserID uuid.UUID) error {
	return s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, DevTenantID), func(ctx context.Context) error {
		now := s.now()
		if err := s.d.Tenants.UpsertDev(ctx, DevTenantID, DevTenantName, devUserID, now); err != nil {
			return err
		}
		if _, err := s.d.Memberships.Insert(ctx, Membership{TenantID: DevTenantID, UserID: devUserID, Role: domain.RoleAdmin}, now); err != nil {
			return err
		}
		return s.d.Installation.MarkDone(ctx, now)
	})
}
