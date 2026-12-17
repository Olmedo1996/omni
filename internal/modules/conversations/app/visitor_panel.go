package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// VisitorInfo is what the conversation panel shows of a web widget visitor (spec 0028).
type VisitorInfo struct {
	// Online: a visitor of the contact has the widget open now.
	Online bool
	// PageURL is the page the contact last wrote from; Browser its browser family and
	// system ("Firefox, Windows"). Empty when unknown.
	PageURL, Browser string
}

// Visitors is what conversations needs of the web widget (spec 0028), in the transaction
// of ctx. found is false when the contact never used the widget of the connection.
type Visitors interface {
	Visitor(ctx context.Context, connection, contact uuid.UUID) (v VisitorInfo, found bool, err error)
}

// UseVisitors connects the web widget (spec 0028). Bootstrap calls it once the webchat
// module, which imports this one, exists.
func (s *Service) UseVisitors(v Visitors) { s.d.Visitors = v }

// visitor returns the widget visitor of a conversation whose channel has one, else nil.
func (s *Service) visitor(ctx context.Context, c domain.Conversation, caps ChannelCaps) (*VisitorInfo, error) {
	if !caps.Typing || s.d.Visitors == nil {
		return nil, nil
	}
	conn, _, err := s.d.Inboxes.Channel(ctx, c.InboxID)
	if err != nil {
		return nil, err
	}
	v, found, err := s.d.Visitors.Visitor(ctx, conn, c.ContactID)
	if err != nil || !found {
		return nil, err
	}
	return &v, nil
}
