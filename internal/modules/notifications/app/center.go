package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/notifications/domain"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
)

// Item is one row of the notice center.
type Item struct {
	domain.Notification
	ConversationNumber int64
	ContactID          uuid.UUID
}

// Page is a page of the notice center.
type Page struct {
	Items []Item
	Next  *Cursor
}

// List returns a page of the person's notices of the inboxes they see (§7).
func (s *Service) List(ctx context.Context, unreadOnly bool, after *Cursor) (Page, error) {
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return Page{}, err
	}
	var out Page
	err = s.d.Tx.WithTenant(withTenant(ctx, a.TenantID), func(ctx context.Context) error {
		access, member, err := s.d.Directory.Access(ctx, a.UserID)
		if err != nil || !member {
			return err
		}
		rows, err := s.d.Repo.List(ctx, a.UserID, access, unreadOnly, after, domain.PageSize+1)
		if err != nil {
			return err
		}
		if len(rows) > domain.PageSize {
			rows = rows[:domain.PageSize]
			last := rows[len(rows)-1]
			out.Next = &Cursor{At: last.LastActivityAt, ID: last.ID}
		}
		ids := make([]uuid.UUID, len(rows))
		for i, r := range rows {
			ids[i] = r.ConversationID
		}
		briefs, err := s.d.Directory.Briefs(ctx, ids)
		if err != nil {
			return err
		}
		for _, r := range rows {
			b, ok := briefs[r.ConversationID]
			if !ok {
				continue // the conversation went away in between
			}
			out.Items = append(out.Items, Item{Notification: r, ConversationNumber: b.Number, ContactID: b.ContactID})
		}
		return nil
	})
	return out, err
}

// CountUnread is how many unread notices the person has of the inboxes they see.
func (s *Service) CountUnread(ctx context.Context) (int, error) {
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return 0, err
	}
	var n int
	err = s.d.Tx.WithTenant(withTenant(ctx, a.TenantID), func(ctx context.Context) error {
		access, member, err := s.d.Directory.Access(ctx, a.UserID)
		if err != nil || !member {
			return err
		}
		n, err = s.d.Repo.CountUnread(ctx, a.UserID, access, domain.MaxCount)
		return err
	})
	return n, err
}

// MarkRead marks one of the person's notices read.
func (s *Service) MarkRead(ctx context.Context, id uuid.UUID) error {
	return s.change(ctx, func(ctx context.Context, a Actor) error {
		return s.d.Repo.MarkRead(ctx, id, a.UserID, s.d.Clock.Now())
	})
}

// MarkUnread marks one of the person's notices unread again.
func (s *Service) MarkUnread(ctx context.Context, id uuid.UUID) error {
	return s.change(ctx, func(ctx context.Context, a Actor) error {
		return s.d.Repo.MarkUnread(ctx, id, a.UserID, s.d.Clock.Now())
	})
}

// ReadAll marks every notice of the person in the company read.
func (s *Service) ReadAll(ctx context.Context) error {
	return s.change(ctx, func(ctx context.Context, a Actor) error {
		_, err := s.d.Repo.ReadAll(ctx, a.UserID, s.d.Clock.Now())
		return err
	})
}

// change runs fn for the signed-in person and tells their other panels.
func (s *Service) change(ctx context.Context, fn func(ctx context.Context, a Actor) error) error {
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(withTenant(ctx, a.TenantID), func(ctx context.Context) error {
		if err := fn(ctx, a); err != nil {
			return err
		}
		return s.d.Publisher.NotificationsChanged(ctx, a.TenantID, a.UserID)
	})
}

// PreferencesView is what the preferences page shows.
type PreferencesView struct {
	Types    domain.Preferences
	Settings domain.Settings
}

// Preferences returns the person's preferences, defaults included.
func (s *Service) Preferences(ctx context.Context) (PreferencesView, error) {
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return PreferencesView{}, err
	}
	var v PreferencesView
	err = s.d.Tx.WithTenant(withTenant(ctx, a.TenantID), func(ctx context.Context) error {
		var err error
		if v.Types, err = s.preferences(ctx, a.UserID); err != nil {
			return err
		}
		st, ok, err := s.d.Repo.Settings(ctx, a.UserID)
		if err != nil {
			return err
		}
		if !ok {
			st = domain.DefaultSettings()
		}
		v.Settings = st
		return nil
	})
	return v, err
}

// PutPreferences replaces the person's preferences: every reason, once (§7).
func (s *Service) PutPreferences(ctx context.Context, v PreferencesView) (PreferencesView, error) {
	if len(v.Types) != len(domain.Reasons) || !domain.ValidSoundMode(v.Settings.SoundMode) {
		return PreferencesView{}, domain.ErrInvalidPreferences
	}
	for r := range v.Types {
		if !r.Valid() {
			return PreferencesView{}, domain.ErrInvalidPreferences
		}
	}
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return PreferencesView{}, err
	}
	err = s.d.Tx.WithTenant(withTenant(ctx, a.TenantID), func(ctx context.Context) error {
		if err := s.d.Repo.ReplacePreferences(ctx, a.TenantID, a.UserID, v.Types); err != nil {
			return err
		}
		return s.d.Repo.PutSettings(ctx, a.TenantID, a.UserID, v.Settings)
	})
	if err != nil {
		return PreferencesView{}, err
	}
	return v, nil
}

// PushPublicKey is the VAPID public key, "" without push.
func (s *Service) PushPublicKey(ctx context.Context) (string, error) {
	if _, err := s.d.Auth.Member(ctx); err != nil {
		return "", err
	}
	if !s.d.PushConfigured {
		return "", nil
	}
	return s.d.PublicKey, nil
}

// subscriptionAAD ties a stored subscription to its company and row.
func subscriptionAAD(tenant, id uuid.UUID) []byte {
	return credcrypt.AAD(tenant, id, "notifications.push_subscription")
}

// subscriptionID is the row id of an endpoint in a company: the same on every subscribe, so
// the encryption's AAD stays valid when the browser subscribes again.
func subscriptionID(tenant uuid.UUID, hash []byte) uuid.UUID {
	return uuid.NewSHA1(tenant, hash)
}

// Subscribe stores a browser of the person for pushes (§5.9).
func (s *Service) Subscribe(ctx context.Context, sub domain.Subscription, userAgent string) error {
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return err
	}
	if !s.d.PushConfigured || s.d.Sealer == nil {
		return domain.ErrPushNotConfigured
	}
	if err := domain.ValidateSubscription(sub, s.d.AnyPushHost); err != nil {
		return err
	}
	hash := sha256.Sum256([]byte(sub.Endpoint))
	id := subscriptionID(a.TenantID, hash[:])
	plain, err := json.Marshal(sub)
	if err != nil {
		return err
	}
	secret, keyID, err := s.d.Sealer.Seal(plain, subscriptionAAD(a.TenantID, id))
	if err != nil {
		return err
	}
	return s.d.Tx.WithTenant(withTenant(ctx, a.TenantID), func(ctx context.Context) error {
		if err := s.d.Repo.SaveSubscription(ctx, a.TenantID, a.UserID, id, hash[:], secret, keyID, domain.BrowserFamily(userAgent)); err != nil {
			return err
		}
		return s.d.Repo.TrimSubscriptions(ctx, a.UserID, domain.MaxSubscriptions)
	})
}

// Unsubscribe forgets a browser of the person.
func (s *Service) Unsubscribe(ctx context.Context, endpoint string) error {
	a, err := s.d.Auth.Member(ctx)
	if err != nil {
		return err
	}
	hash := sha256.Sum256([]byte(endpoint))
	return s.d.Tx.WithTenant(withTenant(ctx, a.TenantID), func(ctx context.Context) error {
		return s.d.Repo.DeleteSubscriptionByHash(ctx, a.UserID, hash[:])
	})
}
