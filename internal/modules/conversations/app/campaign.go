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

// CampaignSent is where the message went.
type CampaignSent struct {
	ConversationID, MessageID uuid.UUID
}

// SendCampaign opens (or reuses) the contact's conversation in the inbox and sends the
// template, each step in its own transaction: the template is read from the provider with
// no transaction open. problem names why it could not go (a blocked contact, a template the
// provider does not have, variables that do not match); err is for what may work on a retry.
func (s *Service) SendCampaign(ctx context.Context, in CampaignSend) (CampaignSent, string, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return CampaignSent{}, "", ptenancy.ErrNoTenant
	}
	ctx = WithAutomation(ctx, Automation{TenantID: tenant, RuleName: CampaignSenderPrefix + in.Name})
	var out CampaignSent
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		ok, err := s.d.Contacts.Writable(ctx, in.Contact)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrContactBlocked
		}
		o, err := s.FindOrCreate(ctx, in.Inbox, in.Contact, domain.ActorAutomation, nil)
		if err != nil {
			return err
		}
		out.ConversationID = o.Conversation.ID
		return nil
	})
	if p := campaignProblem(err); p != "" {
		return CampaignSent{}, p, nil
	}
	if err != nil {
		return CampaignSent{}, "", err
	}
	t := in.Template
	m, _, err := s.Send(ctx, out.ConversationID, SendInput{Kind: domain.KindMessage, Template: &t, ClientMessageID: in.ClientID})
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
