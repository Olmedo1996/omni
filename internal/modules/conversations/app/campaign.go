package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Spec 0059: a campaign sends an approved template to a contact through the conversation of
// the contact in the inbox, so the customer's answer is attended like any other.

// CampaignSenderPrefix starts the label of a campaign's messages: "campaign:<name>".
const CampaignSenderPrefix = "campaign:"

// CampaignSend is one message of a campaign.
type CampaignSend struct {
	Inbox, Contact uuid.UUID
	Template       domain.TemplateRequest
	// ClientID makes a retry find the message already sent.
	ClientID string
	// Name is the campaign's, shown as the sender of the message.
	Name string
}

// CampaignEmail is one mail of an email campaign (spec 0059 PR 2): its subject and Markdown
// body are filled, and its unsubscribe addresses go in the mail's headers and foot.
type CampaignEmail struct {
	Inbox, Contact                   uuid.UUID
	Subject, Body                    string
	ListUnsubscribe, UnsubscribePage string
	ClientID, Name                   string
}

// CampaignSent is where the message went.
type CampaignSent struct {
	ConversationID, MessageID uuid.UUID
}

// SendCampaign opens (or reuses) the contact's conversation in the inbox and sends the
// template, each step in its own transaction: the template is read from the provider with
// no transaction open. problem names why it could not go (a blocked contact, a template the
// provider does not have, variables that do not match); err is for what may work on a retry.
func (s *Service) SendCampaign(ctx context.Context, in CampaignSend) (CampaignSent, string, error) {
	ctx, out, problem, err := s.campaignConversation(ctx, in.Inbox, in.Contact, in.Name)
	if problem != "" || err != nil {
		return out, problem, err
	}
	t := in.Template
	return s.sendCampaign(ctx, out, SendInput{Kind: domain.KindMessage, Template: &t, ClientMessageID: in.ClientID})
}

// campaignConversation opens (or reuses) the contact's conversation in the inbox, in its own
// transaction, and returns ctx as the campaign's automation, the sender of its messages.
func (s *Service) campaignConversation(ctx context.Context, inbox, contact uuid.UUID, name string) (context.Context, CampaignSent, string, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ctx, CampaignSent{}, "", ptenancy.ErrNoTenant
	}
	ctx = WithAutomation(ctx, Automation{TenantID: tenant, RuleName: CampaignSenderPrefix + name})
	var out CampaignSent
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		ok, err := s.d.Contacts.Writable(ctx, contact)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrContactBlocked
		}
		o, err := s.FindOrCreate(ctx, inbox, contact, domain.ActorAutomation, nil)
		if err != nil {
			return err
		}
		out.ConversationID = o.Conversation.ID
		return nil
	})
	if p := campaignProblem(err); p != "" {
		return ctx, CampaignSent{}, p, nil
	}
	return ctx, out, "", err
}

// SendCampaignEmail opens (or reuses) the contact's conversation in the email inbox and
// sends the mail, with its subject and unsubscribe addresses. problem and err as SendCampaign.
func (s *Service) SendCampaignEmail(ctx context.Context, in CampaignEmail) (CampaignSent, string, error) {
	ctx, out, problem, err := s.campaignConversation(ctx, in.Inbox, in.Contact, in.Name)
	if problem != "" || err != nil {
		return out, problem, err
	}
	subject := in.Subject
	return s.sendCampaign(ctx, out, SendInput{Kind: domain.KindMessage, Body: in.Body, ClientMessageID: in.ClientID,
		Email: &EmailInput{Subject: &subject, ListUnsubscribe: in.ListUnsubscribe, UnsubscribePage: in.UnsubscribePage}})
}

// sendCampaign sends the message of a campaign in the conversation of out.
func (s *Service) sendCampaign(ctx context.Context, out CampaignSent, in SendInput) (CampaignSent, string, error) {
	m, _, err := s.Send(ctx, out.ConversationID, in)
	if p := campaignProblem(err); p != "" {
		return out, p, nil
	}
	if err != nil {
		return out, "", err
	}
	out.MessageID = m.ID
	return out, "", nil
}

// campaignProblem names the failures a retry would not mend.
func campaignProblem(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, domain.ErrCapabilityUnsupported):
		return "no_templates"
	case errors.Is(err, domain.ErrTemplateNotFound):
		return "template_not_found"
	case errors.Is(err, domain.ErrTemplateVariables):
		return "template_variables"
	}
	return stepProblem(err)
}

// ConsentListener hears every message a contact writes, in its transaction (spec 0059): an
// opt-out or opt-in word changes the contact's consent. Set late with UseConsent.
type ConsentListener interface {
	Heard(ctx context.Context, conversation, contact, message uuid.UUID, body string) error
}

// UseConsent connects the listener of opt-out and opt-in words.
func (s *Service) UseConsent(l ConsentListener) { s.d.Consent = l }

// ConsentSender labels the reply to an opt-out or opt-in word.
const ConsentSender = "consent"

// SendConsentReply answers an opt-out or opt-in word with the company's text, as the
// automatic reply "consent". sent false with a problem when it cannot go (window closed,
// blocked contact); a retry with the same client id finds the message.
func (s *Service) SendConsentReply(ctx context.Context, conversation uuid.UUID, text, clientID string) (sent bool, problem string, err error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return false, "", domain.ErrForbidden
	}
	ctx = WithAutomation(ctx, Automation{TenantID: tenant, RuleName: ConsentSender})
	_, created, err := s.Send(ctx, conversation, SendInput{Kind: domain.KindMessage, Body: text, ClientMessageID: clientID})
	if reason := stepProblem(err); reason != "" {
		return false, reason, nil
	}
	return created, "", err
}
