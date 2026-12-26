package app

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	"github.com/Olmedo1996/omni/internal/platform/audit"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/webchat/domain"
)

// Actor is the admin making a change, for the audit lines.
type Actor struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
}

// Admin checks that the person of the request may configure inboxes.
type Admin interface {
	Authorize(ctx context.Context) (Actor, error)
}

// Panel are what the settings screens need of inboxes and connections.
type Panel interface {
	// Connection is the widget connection of an inbox, in the transaction of ctx;
	// domain.ErrNotFound when the inbox does not exist or is not a widget.
	Connection(ctx context.Context, inbox uuid.UUID) (uuid.UUID, error)
	// Key is the public key of a widget connection. Opens its own transaction.
	Key(ctx context.Context, connection uuid.UUID) (string, error)
	// Secrets are the identity secrets of a widget connection. Opens its own transaction.
	Secrets(ctx context.Context, connection uuid.UUID) (domain.Secrets, error)
	// ReplaceSecrets stores new identity credentials (re-encrypted like any credential).
	ReplaceSecrets(ctx context.Context, connection uuid.UUID, creds map[string]string) error
}

// Settings returns the settings of the widget of an inbox.
func (s *Service) Settings(ctx context.Context, inbox uuid.UUID) (domain.Settings, error) {
	if _, err := s.d.Admin.Authorize(ctx); err != nil {
		return domain.Settings{}, err
	}
	var out domain.Settings
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		conn, err := s.d.Panel.Connection(ctx, inbox)
		if err != nil {
			return err
		}
		out, err = s.d.Repo.Widget(ctx, conn)
		return err
	})
	return out, err
}

// SaveSettings changes the settings if st.Version is the one the admin read.
func (s *Service) SaveSettings(ctx context.Context, inbox uuid.UUID, st domain.Settings) (domain.Settings, error) {
	a, err := s.d.Admin.Authorize(ctx)
	if err != nil {
		return domain.Settings{}, err
	}
	st, err = st.Normalize()
	if err != nil {
		return domain.Settings{}, err
	}
	var out domain.Settings
	var domainsChanged, filesChanged bool
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		conn, err := s.d.Panel.Connection(ctx, inbox)
		if err != nil {
			return err
		}
		before, err := s.d.Repo.Widget(ctx, conn)
		if err != nil {
			return err
		}
		domainsChanged = !slices.Equal(before.AllowedDomains, st.AllowedDomains)
		filesChanged = before.AllowAttachments != st.AllowAttachments
		if out, err = s.d.Repo.SaveWidget(ctx, conn, st, s.d.Clock.Now()); err != nil {
			return err
		}
		if ch := audit.DiffValues(before, out, []string{"version", "updated_at"}); len(ch) > 0 {
			return audit.Record(ctx, audit.Event{Action: "inbox.chat_settings_changed", TargetType: audit.TargetInbox, TargetID: inbox, Changes: ch})
		}
		return nil
	})
	if err == nil {
		attrs := []slog.Attr{slog.Bool("domains_changed", domainsChanged)}
		if filesChanged {
			attrs = append(attrs, slog.Bool("allow_attachments", out.AllowAttachments))
		}
		s.audit(ctx, "webchat.settings_changed", a, inbox, attrs...)
	}
	return out, err
}

// Installation returns the public key and the identity secret of the widget of an inbox.
func (s *Service) Installation(ctx context.Context, inbox uuid.UUID) (string, domain.Secrets, error) {
	a, err := s.d.Admin.Authorize(ctx)
	if err != nil {
		return "", domain.Secrets{}, err
	}
	conn, err := s.connection(ctx, inbox)
	if err != nil {
		return "", domain.Secrets{}, err
	}
	key, err := s.d.Panel.Key(ctx, conn)
	if err != nil {
		return "", domain.Secrets{}, err
	}
	sec, err := s.d.Panel.Secrets(ctx, conn)
	if err != nil {
		return "", domain.Secrets{}, err
	}
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		return audit.Record(ctx, audit.Event{Action: "inbox.chat_secret_viewed", TargetType: audit.TargetInbox, TargetID: inbox})
	}); err != nil {
		return "", domain.Secrets{}, err
	}
	s.audit(ctx, "webchat.secret_viewed", a, inbox)
	return key, sec, nil
}

// WidgetKey is the public key of the widget of an inbox of the company of ctx, without a
// permission check: the help center (spec 0049) puts it on that company's public pages, and
// the key is public anyway (it is in the install snippet of every site).
// domain.ErrNotFound when the inbox is not a widget of the company.
func (s *Service) WidgetKey(ctx context.Context, inbox uuid.UUID) (string, error) {
	conn, err := s.connection(ctx, inbox)
	if err != nil {
		return "", err
	}
	return s.d.Panel.Key(ctx, conn)
}

// RotateSecret makes a new identity secret; the old one keeps working for 24 hours so the
// site can deploy the new one (spec 0028 §7).
func (s *Service) RotateSecret(ctx context.Context, inbox uuid.UUID) (domain.Secrets, error) {
	a, err := s.d.Admin.Authorize(ctx)
	if err != nil {
		return domain.Secrets{}, err
	}
	conn, err := s.connection(ctx, inbox)
	if err != nil {
		return domain.Secrets{}, err
	}
	cur, err := s.d.Panel.Secrets(ctx, conn)
	if err != nil {
		return domain.Secrets{}, err
	}
	next, err := domain.NewSecret(s.d.Random)
	if err != nil {
		return domain.Secrets{}, err
	}
	creds := domain.Rotated(cur.Current, next, s.d.Clock.Now())
	if err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if err := s.d.Panel.ReplaceSecrets(ctx, conn, creds); err != nil {
			return err
		}
		return audit.Record(ctx, audit.Event{Action: "inbox.chat_secret_rotated", TargetType: audit.TargetInbox, TargetID: inbox,
			Changes: []audit.Change{{Field: "identity_secret", Secret: true}}})
	}); err != nil {
		return domain.Secrets{}, err
	}
	s.audit(ctx, "webchat.secret_rotated", a, inbox)
	return domain.SecretsFrom(creds), nil
}

// audit writes an audit line of a change to a widget (spec 0028 §10), never a secret.
func (s *Service) audit(ctx context.Context, event string, a Actor, inbox uuid.UUID, attrs ...slog.Attr) {
	all := append([]slog.Attr{
		slog.String("event", event), slog.String("result", "ok"),
		slog.String("tenant_id", a.TenantID.String()), slog.String("actor_user_id", a.UserID.String()),
		slog.String("inbox_id", inbox.String()),
	}, attrs...)
	s.d.Logger.LogAttrs(ctx, slog.LevelInfo, "webchat event", all...)
}

func (s *Service) connection(ctx context.Context, inbox uuid.UUID) (uuid.UUID, error) {
	var conn uuid.UUID
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		var err error
		conn, err = s.d.Panel.Connection(ctx, inbox)
		return err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return uuid.Nil, domain.ErrNotFound
	}
	return conn, err
}
