package bootstrap

import (
	"context"
	"errors"
	"log/slog"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/ai"
	"github.com/Olmedo1996/omni/internal/modules/channels/meta"
	"github.com/Olmedo1996/omni/internal/modules/channels/simulator"
	"github.com/Olmedo1996/omni/internal/modules/channels/telegram"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/modules/webchat"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
)

// aiIdentities tells the AI's external actions who the customer of a conversation is on the
// channel (spec 0064 §5.4): the WhatsApp phone, the Telegram, Messenger or Instagram
// identifier, or the identifier a site signed for a widget visitor. The sender of an email is
// never trusted: anyone can write one.
type aiIdentities struct {
	conversations *conversations.Module
	inboxes       *inboxes.Module
	integrations  *integrations.Module
	contacts      *contacts.Module
	webchat       *webchat.Module
}

var _ ai.Identities = aiIdentities{}

func (a aiIdentities) Identity(ctx context.Context, conversation uuid.UUID) (ai.Identity, error) {
	inbox, contact, err := a.conversations.InboxAndContact(ctx, conversation)
	if err != nil {
		return ai.Identity{}, err
	}
	in, err := a.inboxes.Get(ctx, inbox)
	if err != nil {
		return ai.Identity{}, err
	}
	conn, err := a.integrations.Get(ctx, in.ConnectionID)
	if err != nil {
		return ai.Identity{}, err
	}
	switch conn.Provider {
	case webchat.Key:
		if a.webchat == nil {
			return ai.Identity{}, nil
		}
		id, err := a.webchat.VerifiedIdentifier(ctx, in.ConnectionID, contact)
		return ai.Identity{Identifier: id}, err
	case whatsapp.Key, simulator.Key, telegram.Key, meta.Messenger, meta.Instagram:
	default:
		return ai.Identity{}, nil // email and any other channel: no identity
	}
	idn, err := a.contacts.ReplyIdentity(ctx, contact, in.ConnectionID)
	if errors.Is(err, contacts.ErrNotFound) {
		return ai.Identity{}, nil
	}
	if err != nil {
		return ai.Identity{}, err
	}
	if conn.Provider == whatsapp.Key || conn.Provider == simulator.Key {
		return ai.Identity{Phone: idn.ExternalID}, nil
	}
	return ai.Identity{Identifier: idn.ExternalID}, nil
}

// workerLimiter is the limit of external calls per company in the worker process (spec 0064
// §5.5), on the same Valkey as the API; without VALKEY_URL there is none.
func workerLimiter(cfg config.Config, logger *slog.Logger) ai.Limiter {
	if cfg.ValkeyURL == "" {
		return nil
	}
	rdb, err := ratelimit.NewValkeyClient(cfg.ValkeyURL)
	if err != nil {
		logger.Warn("bootstrap: no limit of AI external calls in the worker", slog.String("error", err.Error()))
		return nil
	}
	return ratelimit.NewKeyedLimiter(rdb, cfg.RateLimitKey, ai.RateLimits(), logger)
}
