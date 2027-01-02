// Package mail renders the notification emails (es, en) and sends them with a mail.Sender.
// Plain text, and never the text of a message (spec 0030 §5.8): names are written by the
// company or the customer, so nothing is interpreted as markup.
package mail

import (
	"context"
	"fmt"
	"strings"

	"github.com/Olmedo1996/omni/internal/modules/notifications/app"
	"github.com/Olmedo1996/omni/internal/modules/notifications/domain"
	"github.com/Olmedo1996/omni/internal/platform/mail"
)

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80]) + "…"
	}
	return s
}

// what says why the person gets the email, in locale.
func what(locale string, r domain.Reason, count int32) string {
	en := locale == "en"
	switch r {
	case domain.ReasonAssigned:
		if en {
			return "was assigned to you"
		}
		return "te fue asignada"
	case domain.ReasonMention:
		if en {
			return "has a note that mentions you"
		}
		return "tiene una nota que te menciona"
	case domain.ReasonNewConversation:
		if en {
			return "is new and has no owner"
		}
		return "es nueva y no tiene responsable"
	case domain.ReasonSLAMissed:
		if en {
			return "missed a target of its SLA"
		}
		return "incumplió un objetivo de su SLA"
	case domain.ReasonReminder:
		if en {
			return "has a reminder for you"
		}
		return "tiene un recordatorio para ti"
	case domain.ReasonOrderPaid:
		if en {
			return "has an order that was paid"
		}
		return "tiene un pedido que se pagó"
	default:
		switch {
		case en && count > 1:
			return fmt.Sprintf("has %d new messages", count)
		case en:
			return "has a new message"
		case count > 1:
			return fmt.Sprintf("tiene %d mensajes nuevos", count)
		default:
			return "tiene un mensaje nuevo"
		}
	}
}

// Render returns the email in its locale (es when unknown).
func Render(locale string, e app.Email) mail.Message {
	contact, inbox, tenant := oneLine(e.ContactName), oneLine(e.InboxName), oneLine(e.TenantName)
	conv := fmt.Sprintf("#%d", e.ConversationNumber)
	if contact != "" {
		conv += " · " + contact
	}
	var subject, text string
	if locale == "en" {
		subject = fmt.Sprintf("Conversation %s %s", conv, what(locale, e.Reason, e.Count))
		text = fmt.Sprintf("Hi,\n\nConversation %s in %s (%s) %s.\n", conv, inbox, tenant, what(locale, e.Reason, e.Count))
		text += fmt.Sprintf("\nOpen it:\n%s\n", e.Link)
		text += "\nYou get this email because the notice is still unread. You can change which emails you get in Settings > Notifications.\n"
	} else {
		subject = fmt.Sprintf("La conversación %s %s", conv, what(locale, e.Reason, e.Count))
		text = fmt.Sprintf("Hola:\n\nLa conversación %s de %s (%s) %s.\n", conv, inbox, tenant, what(locale, e.Reason, e.Count))
		text += fmt.Sprintf("\nÁbrela:\n%s\n", e.Link)
		text += "\nRecibes este email porque el aviso sigue sin leer. Puedes elegir qué emails recibir en Ajustes > Avisos.\n"
	}
	return mail.Message{To: e.To, Subject: subject, Text: text}
}

// Mailer implements app.Mailer.
type Mailer struct{ Sender mail.Sender }

var _ app.Mailer = Mailer{}

// SendNotification renders and sends one email.
func (m Mailer) SendNotification(ctx context.Context, locale string, e app.Email) error {
	msg := Render(locale, e)
	if err := msg.Validate(); err != nil {
		return nil // an address mail cannot take: nothing to retry
	}
	return m.Sender.Send(ctx, msg)
}
