package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// Remembered devices (spec 0046): a browser the person chose to remember at the second
// step skips it for 30 days. Only the hash of the cookie's secret is stored.

var trustedDeviceTotal = counter("omni.auth.trusted_device", "Remembered devices by result: remembered, used, forgotten.")

// findDevice reads the unexpired device of the cookie secret token, in its own
// transaction.
func (s *Service) findDevice(ctx context.Context, token string) (domain.TrustedDevice, error) {
	var d domain.TrustedDevice
	err := s.global(ctx, "trusted_device.find", func(ctx context.Context) error {
		var err error
		d, err = s.d.MFA.FindDevice(ctx, s.d.Random.Hash(token), s.now())
		return err
	})
	return d, err
}

// currentDeviceTx is the id of the device of the cookie secret token when it belongs to
// userID, uuid.Nil otherwise, in the transaction of ctx.
func (s *Service) currentDeviceTx(ctx context.Context, userID uuid.UUID, token string) (uuid.UUID, error) {
	if token == "" {
		return uuid.Nil, nil
	}
	d, err := s.d.MFA.FindDevice(ctx, s.d.Random.Hash(token), s.now())
	switch {
	case errors.Is(err, domain.ErrDeviceNotFound):
		return uuid.Nil, nil
	case err != nil:
		return uuid.Nil, err
	case d.UserID != userID:
		return uuid.Nil, nil
	}
	return d.ID, nil
}

// rememberDeviceTx remembers the browser of userAgent for userID and returns the secret
// for its cookie, in the transaction of ctx. The oldest use goes past
// domain.MaxTrustedDevices.
func (s *Service) rememberDeviceTx(ctx context.Context, userID uuid.UUID, userAgent string) (string, error) {
	token, hash, err := s.d.Random.New()
	if err != nil {
		return "", err
	}
	now := s.now()
	err = s.d.MFA.InsertDevice(ctx, NewTrustedDevice{
		ID: s.d.IDs.New(), UserID: userID, TokenHash: hash,
		Label: domain.DeviceLabel(userAgent), ExpiresAt: now.Add(domain.TrustedDeviceTTL),
	}, domain.MaxTrustedDevices, now)
	return token, err
}

// ListDevices returns the remembered devices of the user, the latest use first, marking
// the one of device, the cookie of this browser.
func (s *Service) ListDevices(ctx context.Context, a Authenticated, device string) ([]domain.TrustedDevice, error) {
	var out []domain.TrustedDevice
	err := s.global(ctx, "list_trusted_devices", func(ctx context.Context) error {
		current, err := s.currentDeviceTx(ctx, a.UserID, device)
		if err != nil {
			return err
		}
		if out, err = s.d.MFA.ListDevices(ctx, a.UserID, s.now()); err != nil {
			return err
		}
		for i := range out {
			out[i].Current = out[i].ID == current
		}
		return nil
	})
	return out, err
}

// ForgetDevice forgets one remembered device of the user; current says it was the one of
// device, so the browser's cookie goes too. domain.ErrDeviceNotFound (404) when it is not
// one of theirs: another person's device is never revealed.
func (s *Service) ForgetDevice(ctx context.Context, a Authenticated, id uuid.UUID, device string) (current bool, err error) {
	err = s.global(ctx, "forget_trusted_device", func(ctx context.Context) error {
		mine, err := s.currentDeviceTx(ctx, a.UserID, device)
		if err != nil {
			return err
		}
		ok, err := s.d.MFA.DeleteDevice(ctx, a.UserID, id)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrDeviceNotFound
		}
		current = mine == id
		return nil
	})
	if err == nil {
		count(ctx, trustedDeviceTotal, attributeResult("forgotten"))
		s.securityEvent(ctx, "trusted_device", "forgotten", a.UserID, a.SessionID, "")
	}
	return current, err
}

// ForgetDevices forgets every remembered device of the user, this browser's included.
func (s *Service) ForgetDevices(ctx context.Context, a Authenticated) error {
	var n int64
	err := s.global(ctx, "forget_trusted_devices", func(ctx context.Context) error {
		var err error
		n, err = s.d.MFA.DeleteDevices(ctx, a.UserID, uuid.Nil)
		return err
	})
	if err == nil && n > 0 {
		count(ctx, trustedDeviceTotal, attributeResult("forgotten"))
		s.securityEvent(ctx, "trusted_device", "forgotten_all", a.UserID, a.SessionID, "")
	}
	return err
}
