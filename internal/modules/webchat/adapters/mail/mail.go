// Package mail renders the email notice of the widget (es, en) and sends it with a
// mail.Sender. Plain text: the inbox and agent names are written by the company and the
// link comes from the visitor's browser, so nothing is interpreted as markup.
package mail

import (
	"context"
	"fmt"
	"strings"

	"github.com/Olmedo1996/omni/internal/modules/webchat/app"
	"github.com/Olmedo1996/omni/internal/platform/mail"
)

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// Render returns the notice in its locale (es when unknown).
func Render(e app.NoticeEmail) mail.Message {
	inbox, agent := oneLine(e.InboxName), oneLine(e.AgentName)
	var subject, text string
	if e.Locale == "en" {
		if agent == "" {
			agent = inbox
		}
		subject = fmt.Sprintf("You have a reply from %s", agent)
		text = fmt.Sprintf("Hi,\n\n%s answered your message to %s.\n", agent, inbox)
		if e.Link != "" {
			text += fmt.Sprintf("\nOpen the chat on the page where you wrote to read it:\n%s\n", e.Link)
		}
		text += "\nYou get this email because you left your address in the chat.\n"
	} else {
		if agent == "" {
			agent = inbox
		}
		subject = fmt.Sprintf("Tienes una respuesta de %s", agent)
		text = fmt.Sprintf("Hola:\n\n%s respondió tu mensaje a %s.\n", agent, inbox)
		if e.Link != "" {
			text += fmt.Sprintf("\nAbre el chat en la página donde escribiste para leerla:\n%s\n", e.Link)
		}
		text += "\nRecibes este email porque dejaste tu dirección en el chat.\n"
	}
	return mail.Message{To: e.To, Subject: subject, Text: text}
}

// Mailer implements app.Mailer.
type Mailer struct{ Sender mail.Sender }

var _ app.Mailer = Mailer{}

// SendNotice renders and sends the notice.
func (m Mailer) SendNotice(ctx context.Context, e app.NoticeEmail) error {
	msg := Render(e)
	if err := msg.Validate(); err != nil {
		return nil // a stored address mail cannot take: nothing to retry
	}
	return m.Sender.Send(ctx, msg)
}
