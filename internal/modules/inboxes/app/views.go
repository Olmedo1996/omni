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
}

// ConnectionView is a connection as an inbox shows it. Everybody sees Provider and
// Status; Admin is nil for people without inboxes.manage.
type ConnectionView struct {
	Provider string
	Status   string
	Admin    *AdminConnection
}

// InboxView is an inbox with what the person is allowed to see of its connection.
type InboxView struct {
	domain.Inbox
	MyAccess   string
	Connection ConnectionView
}

// MemberView is an inbox member with their name, email and company role.
type MemberView struct {
	UserID      uuid.UUID
	DisplayName string
	Email       string
	Role        string
	JoinedAt    time.Time
}

func connectionView(c integrations.Connection, admin bool, url string) ConnectionView {
	v := ConnectionView{Provider: c.Provider, Status: string(c.Status)}
	if !admin {
		return v
	}
	a := &AdminConnection{
		ExternalID: c.ExternalID, Config: c.Config, CredentialsSet: c.CredentialsSet,
		ConnectedAt: c.ConnectedAt, DisconnectedAt: c.DisconnectedAt,
	}
	if url != "" {
		a.WebhookURL = &url
	}
	v.Admin = a
	return v
}
