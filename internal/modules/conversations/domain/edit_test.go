package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

func TestCanEditAndDelete(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	ana, bea := uuid.New(), uuid.New()
	telegram := domain.ChangeCaps{Edit: true, Delete: true, Window: 48 * time.Hour}
	widget := domain.ChangeCaps{Edit: true, Delete: true, Local: true}
	sent := func(mut func(*domain.Message)) domain.Message {
		m := domain.Message{Direction: domain.DirectionOutgoing, Kind: domain.KindMessage, SenderType: domain.ActorUser,
			SenderID: &ana, Delivery: domain.DeliverySent, ContentType: domain.ContentText, CreatedAt: now.Add(-time.Hour)}
		if mut != nil {
			mut(&m)
		}
		return m
	}
	deleted := now

	edits := []struct {
		name   string
		m      domain.Message
		user   uuid.UUID
		caps   domain.ChangeCaps
		action domain.ChangeAction
		err    error
	}{
		{"own message at Telegram", sent(nil), ana, telegram, domain.ChangeProvider, nil},
		{"own message in the widget", sent(nil), ana, widget, domain.ChangeLocal, nil},
		{"someone else's", sent(nil), bea, telegram, 0, domain.ErrNotAuthor},
		{"channel without edits", sent(nil), ana, domain.ChangeCaps{}, 0, domain.ErrEditUnsupported},
		{"past the window", sent(func(m *domain.Message) { m.CreatedAt = now.Add(-49 * time.Hour) }), ana, telegram, 0, domain.ErrEditExpired},
		{"still sending", sent(func(m *domain.Message) { m.Delivery = domain.DeliveryPending }), ana, telegram, 0, domain.ErrMessagePending},
		{"never arrived", sent(func(m *domain.Message) { m.Delivery = domain.DeliveryFailed }), ana, telegram, 0, domain.ErrEditUnsupported},
		{"with files", sent(func(m *domain.Message) { m.Attachments = []domain.Attachment{{}} }), ana, telegram, 0, domain.ErrEditUnsupported},
		{"a template", sent(func(m *domain.Message) { n := "hello"; m.TemplateName = &n }), ana, telegram, 0, domain.ErrEditUnsupported},
		{"deleted", sent(func(m *domain.Message) { m.DeletedAt = &deleted }), ana, telegram, 0, domain.ErrEditUnsupported},
		{"the contact's", sent(func(m *domain.Message) { m.Direction = domain.DirectionIncoming }), ana, telegram, 0, domain.ErrEditUnsupported},
		{"a rule's", sent(func(m *domain.Message) { m.SenderType = domain.ActorAutomation }), ana, telegram, 0, domain.ErrNotAuthor},
		{"own note, no window", sent(func(m *domain.Message) {
			m.Kind, m.Delivery, m.CreatedAt = domain.KindNote, domain.DeliveryNone, now.Add(-30*24*time.Hour)
		}), ana, domain.ChangeCaps{}, domain.ChangeLocal, nil},
	}
	for _, c := range edits {
		got, err := domain.CanEdit(c.m, c.user, c.caps, now)
		if !errors.Is(err, c.err) || (err == nil && got != c.action) {
			t.Errorf("edit %s: got %v, %v; want %v, %v", c.name, got, err, c.action, c.err)
		}
	}

	deletes := []struct {
		name   string
		m      domain.Message
		user   uuid.UUID
		admin  bool
		caps   domain.ChangeCaps
		action domain.ChangeAction
		err    error
	}{
		{"own message at Telegram", sent(nil), ana, false, telegram, domain.ChangeProvider, nil},
		{"an administrator deletes another's", sent(nil), bea, true, telegram, domain.ChangeProvider, nil},
		{"an agent may not", sent(nil), bea, false, telegram, 0, domain.ErrNotAuthor},
		{"channel without deletion", sent(nil), ana, false, domain.ChangeCaps{}, 0, domain.ErrDeleteUnsupported},
		{"past the window", sent(func(m *domain.Message) { m.CreatedAt = now.Add(-49 * time.Hour) }), ana, false, telegram, 0, domain.ErrDeleteExpired},
		{"never arrived: only in omni", sent(func(m *domain.Message) { m.Delivery = domain.DeliveryFailed }), ana, false, telegram, domain.ChangeLocal, nil},
		{"still sending", sent(func(m *domain.Message) { m.Delivery = domain.DeliveryUnknown }), ana, false, telegram, 0, domain.ErrMessagePending},
		{"the contact's", sent(func(m *domain.Message) { m.Direction = domain.DirectionIncoming }), ana, true, telegram, 0, domain.ErrDeleteUnsupported},
		{"a note of another, by an administrator", sent(func(m *domain.Message) { m.Kind = domain.KindNote }), bea, true, domain.ChangeCaps{}, domain.ChangeLocal, nil},
	}
	for _, c := range deletes {
		got, err := domain.CanDelete(c.m, c.user, c.admin, c.caps, now)
		if !errors.Is(err, c.err) || (err == nil && got != c.action) {
			t.Errorf("delete %s: got %v, %v; want %v, %v", c.name, got, err, c.action, c.err)
		}
	}
}
