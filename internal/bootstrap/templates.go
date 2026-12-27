package bootstrap

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// valkeyCache keeps provider answers (the templates of a connection, spec 0020) in Valkey
// for a short time. A failure is a miss: the caller asks the provider again. The values
// are what a provider lists, never secrets.
type valkeyCache struct{ rdb *redis.Client }

var _ integrations.Cache = valkeyCache{}

func (c valkeyCache) Get(ctx context.Context, key string) ([]byte, bool) {
	b, err := c.rdb.Get(ctx, key).Bytes()
	return b, err == nil
}

func (c valkeyCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) {
	_ = c.rdb.Set(ctx, key, value, ttl).Err()
}

// providerCache returns the cache of integrations, or nil without Valkey (development).
func providerCache(rdb *redis.Client) integrations.Cache {
	if rdb == nil {
		return nil
	}
	return valkeyCache{rdb: rdb}
}

// conversationChannels answers what conversations asks of the providers: their
// capabilities, and an approved template filled with the agent's values.
type conversationChannels struct{ integrations *integrations.Module }

var _ conversations.Channels = conversationChannels{}

func (c conversationChannels) Capabilities(provider string) conversations.ChannelCaps {
	caps := c.integrations.Capabilities(provider)
	return conversations.ChannelCaps{
		ReplyWindow: caps.ReplyWindow, Templates: caps.Templates, MaxTextLength: caps.MaxTextLength, Typing: caps.Typing,
		FileFits: caps.FileFits, MaxDownloadBytes: caps.MaxDownloadBytes, Email: caps.Email,
		Reactions: caps.Reactions, ReactionsLocal: caps.ReactionsLocal, ReactionMaxAge: caps.ReactionMaxAge,
		HumanAgentWindow: caps.HumanAgentWindow, Quote: caps.Quote, Options: caps.Options,
		Change: conversations.ChangeCaps{Edit: caps.Edit, Delete: caps.Delete, Window: caps.EditWindow, Local: caps.ChangesLocal},
	}
}

func (c conversationChannels) RenderTemplate(ctx context.Context, connection uuid.UUID, t conversations.TemplateRequest) (string, error) {
	tpl, err := c.integrations.Template(ctx, connection, t.Name, t.Language)
	switch {
	case err == nil:
	case errors.Is(err, integrations.ErrTemplateNotFound):
		return "", conversations.ErrTemplateNotFound
	case errors.Is(err, integrations.ErrUnsupported):
		return "", conversations.ErrCapabilityUnsupported
	case errors.Is(err, integrations.ErrCredentialsInvalid):
		return "", conversations.ErrCredentialsInvalid
	case errors.Is(err, integrations.ErrNotFound):
		return "", conversations.ErrNotConnected
	case errors.Is(err, integrations.ErrUnavailable):
		return "", conversations.ErrProviderUnavailable
	default:
		return "", err
	}
	body, ok := tpl.Render(t.Variables)
	if !ok {
		return "", conversations.ErrTemplateVariables
	}
	return body, nil
}
