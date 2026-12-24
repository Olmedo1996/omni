package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// Authors of a transcript line.
const (
	AuthorCustomer = "customer"
	AuthorAgent    = "agent"
	AuthorBot      = "bot"
	AuthorNote     = "note"
	// AuthorAssistant is the AI assistant (spec 0048).
	AuthorAssistant = "assistant"
)

// TranscriptLine is one message as the AI reads it (spec 0040): who wrote it and its text.
type TranscriptLine struct {
	Author string
	Text   string
	At     time.Time
}

// Transcript is the newest messages of a conversation, oldest first, with its contact and the
// provider of its channel. Files, locations and system lines are left out.
type Transcript struct {
	InboxID, ContactID uuid.UUID
	Provider           string
	// Resolved says the conversation is resolved (a FAQ may be made from it, spec 0041).
	Resolved bool
	Lines    []TranscriptLine
}

// Transcript reads the newest messages of a conversation in the transaction of ctx, without
// checking any permission: the AI module checked the person's access first.
func (s *Service) Transcript(ctx context.Context, id uuid.UUID, limit int) (Transcript, error) {
	c, err := s.d.Repo.Get(ctx, id)
	if err != nil {
		return Transcript{}, err
	}
	msgs, err := s.d.Messages.List(ctx, id, 0, limit)
	if err != nil {
		return Transcript{}, err
	}
	out := Transcript{InboxID: c.InboxID, ContactID: c.ContactID, Resolved: c.Status == domain.StatusResolved}
	if _, provider, err := s.d.Inboxes.Channel(ctx, c.InboxID); err == nil {
		out.Provider = provider
	}
	for _, m := range slices.Backward(msgs) {
		text := strings.TrimSpace(m.Body)
		if text == "" || m.SenderType == "system" {
			continue
		}
		author := AuthorAgent
		switch {
		case m.Kind == domain.KindNote:
			author = AuthorNote
		case m.Direction == domain.DirectionIncoming:
			author = AuthorCustomer
		case m.SenderType == "automation":
			author = AuthorBot
		case m.SenderType == domain.ActorAssistant:
			author = AuthorAssistant
		}
		out.Lines = append(out.Lines, TranscriptLine{Author: author, Text: text, At: m.CreatedAt})
	}
	return out, nil
}
