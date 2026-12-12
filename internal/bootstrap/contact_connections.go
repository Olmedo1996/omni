package bootstrap

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
)

// contactConnections answers the contacts module what a connection looks like (spec 0007
// §8.4): its provider (integrations) and a label, the name of the inbox it feeds (inboxes).
// contacts imports neither module; this adapter is the only place that knows both. It runs
// in the transaction of ctx.
type contactConnections struct {
	integrations *integrations.Module
	inboxes      *inboxes.Module
}

var _ contacts.ConnectionLookup = contactConnections{}

func (c contactConnections) Connections(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]contacts.ConnectionInfo, error) {
	conns, err := c.integrations.List(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]contacts.ConnectionInfo, len(conns))
	for id, conn := range conns {
		info := contacts.ConnectionInfo{Provider: conn.Provider}
		switch inbox, err := c.inboxes.ByConnection(ctx, id); {
		case err == nil:
			info.Label = inbox.Name
		case errors.Is(err, inboxes.ErrNotFound):
			// A connection without an inbox has no label.
		default:
			return nil, err
		}
		out[id] = info
	}
	return out, nil
}
