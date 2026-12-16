package app

import (
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// Access says why a person sees an inbox.
const (
	AccessAdmin  = "admin"
	AccessMember = "member"
)

// AdminConnection are the fields of a connection only people with inboxes.manage see.
type AdminConnection struct {
	ExternalID     string
	Config         map[string]string
	CredentialsSet bool
	ConnectedAt    *time.Time
	DisconnectedAt *time.Time
	// WebhookURL is set only by Get, Create and Reconnect, and nil if the connection is
	// disconnected or its token could not be decrypted.
	WebhookURL *string
	// VerifyToken is set with WebhookURL for providers that check it with a token.
	VerifyToken *string
	// Webhook is the result of registering the webhook URL with the provider, for
	// providers where omni registers it (spec 0021 §5.1); nil for the rest.
	Webhook *integrations.WebhookRegistration
}

// ConnectionView is a connection as an inbox shows it. Everybody sees Provider and
// Status; Admin is nil for people without inboxes.manage.
type ConnectionView struct {
	Provider string
	Status   string
	// CredentialsState is "invalid" when the provider rejected the credentials while
	// sending (spec 0020); everybody sees it, because nothing can be sent until it is fixed.
	CredentialsState string
	Admin            *AdminConnection
}

// InboxView is an inbox with what the person is allowed to see of its connection.
type InboxView struct {
	domain.Inbox
	MyAccess   string
	Connection ConnectionView
	// HealthState is the health of an active connection (spec 0023), "" when it has none.
	HealthState string
}

// MemberView is an inbox member with their name, email and company role.
type MemberView struct {
	UserID      uuid.UUID
	DisplayName string
	Email       string
	Role        string
	JoinedAt    time.Time
	AutoAssign  bool
}

func connectionView(c integrations.Connection, admin bool, d integrations.Details, caps integrations.Capabilities) ConnectionView {
	v := ConnectionView{Provider: c.Provider, Status: string(c.Status), CredentialsState: string(c.CredentialsState)}
	if !admin {
		return v
	}
	a := &AdminConnection{
		ExternalID: c.ExternalID, Config: c.Config, CredentialsSet: c.CredentialsSet,
		ConnectedAt: c.ConnectedAt, DisconnectedAt: c.DisconnectedAt,
	}
	if url := d.WebhookURL; url != "" {
		a.WebhookURL = &url
		if tok := d.VerifyToken; tok != "" {
			a.VerifyToken = &tok
		}
	}
	if caps.WebhookRegistration {
		w := c.Webhook
		a.Webhook = &w
	}
	v.Admin = a
	return v
}
