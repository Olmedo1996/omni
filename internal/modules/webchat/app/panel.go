package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/webchat/domain"
)

// Admin checks that the person of the request may configure inboxes.
type Admin interface {
	Authorize(ctx context.Context) error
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
	if err := s.d.Admin.Authorize(ctx); err != nil {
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
	if err := s.d.Admin.Authorize(ctx); err != nil {
		return domain.Settings{}, err
	}
	st, err := st.Normalize()
	if err != nil {
		return domain.Settings{}, err
	}
	var out domain.Settings
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		conn, err := s.d.Panel.Connection(ctx, inbox)
		if err != nil {
			return err
		}
		out, err = s.d.Repo.SaveWidget(ctx, conn, st, s.d.Clock.Now())
		return err
	})
	return out, err
}

// Installation returns the public key and the identity secret of the widget of an inbox.
func (s *Service) Installation(ctx context.Context, inbox uuid.UUID) (string, domain.Secrets, error) {
	if err := s.d.Admin.Authorize(ctx); err != nil {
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
	return key, sec, err
}

// RotateSecret makes a new identity secret; the old one keeps working for 24 hours so the
// site can deploy the new one (spec 0028 §7).
func (s *Service) RotateSecret(ctx context.Context, inbox uuid.UUID) (domain.Secrets, error) {
	if err := s.d.Admin.Authorize(ctx); err != nil {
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
	if err := s.d.Panel.ReplaceSecrets(ctx, conn, creds); err != nil {
		return domain.Secrets{}, err
	}
	return domain.SecretsFrom(creds), nil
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
