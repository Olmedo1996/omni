package app

import (
	"fmt"

	"github.com/Olmedo1996/omni/internal/modules/notifications/domain"
)

// pushText is the body of a push in the person's language (es by default). Never message
// text (§5.9).
func pushText(locale string, r domain.Reason, n int32) string {
	en := locale == "en"
	switch r {
	case domain.ReasonAssigned:
		if en {
			return "This conversation was assigned to you"
		}
		return "Te asignaron esta conversación"
	case domain.ReasonMention:
		if en {
			return "You were mentioned in a note"
		}
		return "Te mencionaron en una nota"
	case domain.ReasonNewConversation:
		if en {
			return "New conversation"
		}
		return "Conversación nueva"
	case domain.ReasonSLAMissed:
		if en {
			return "A target of the SLA was missed"
		}
		return "Se incumplió un objetivo del SLA"
	case domain.ReasonReminder:
		if en {
			return "You have a reminder about this conversation"
		}
		return "Tienes un recordatorio de esta conversación"
	case domain.ReasonOrderPaid:
		if en {
			return "An order of this conversation was paid"
		}
		return "Se pagó un pedido de esta conversación"
	}
	switch {
	case n > 1 && en:
		return fmt.Sprintf("%d new messages", n)
	case n > 1:
		return fmt.Sprintf("%d mensajes nuevos", n)
	case en:
		return "New message"
	}
	return "Mensaje nuevo"
}
