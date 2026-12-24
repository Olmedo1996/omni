package bootstrap

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/modules/realtime"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// healthSignals answers integrations what an evaluation of a connection's health needs
// (spec 0023): the inbox it feeds, its silence threshold and the receipt counters. It runs
// in the transaction of ctx.
type healthSignals struct {
	inboxes  *inboxes.Module
	channels *channels.Module
}

var _ integrations.HealthSignals = healthSignals{}

func (h healthSignals) Signals(ctx context.Context, connection uuid.UUID) (integrations.HealthSignalValues, error) {
	in, err := h.inboxes.ByConnection(ctx, connection)
	switch {
	case errors.Is(err, inboxes.ErrNotFound):
		return integrations.HealthSignalValues{}, integrations.ErrNotFound
	case err != nil:
		return integrations.HealthSignalValues{}, err
	case in.Archived():
		return integrations.HealthSignalValues{}, integrations.ErrNotFound
	}
	sum, err := h.channels.ReceiptSummaryTx(ctx, connection)
	if err != nil {
		return integrations.HealthSignalValues{}, err
	}
	var last *time.Time
	if sum.LastReceivedAt != nil && sum.LastReceivedAt.After(time.Unix(0, 0)) {
		last = sum.LastReceivedAt
	}
	return integrations.HealthSignalValues{
		InboxID: in.ID, InboxName: in.Name, SilenceHours: in.SilenceAlertHours,
		Receipts: integrations.ReceiptSignals{Failed: sum.Failed, StalePending: sum.StalePending, LastReceivedAt: last},
	}, nil
}

// healthAlerts announces a change of a connection's health in the transaction of the
// change: the realtime event to the inbox and one email job per administrator.
type healthAlerts struct{ tenancy *tenancy.Module }

var _ integrations.HealthAlerts = healthAlerts{}

func (h healthAlerts) HealthChangedTx(ctx context.Context, a integrations.HealthAlert) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	if a.Notify {
		if err := realtime.Publish(ctx, realtime.Event{
			Type: realtime.InboxHealthChanged, TenantID: tenant, InboxID: a.InboxID, At: time.Now().UTC(),
		}); err != nil {
			return err
		}
	}
	var kind string
	switch a.Email {
	case integrations.HealthEmailProblem:
		kind = tenancy.HealthAlertProblem
	case integrations.HealthEmailRecovered:
		kind = tenancy.HealthAlertRecovered
	default:
		return nil
	}
	return h.tenancy.EnqueueHealthAlertsTx(ctx, tenancy.HealthAlert{
		InboxID: a.InboxID, InboxName: a.InboxName, Kind: kind, Reasons: a.Reasons,
	})
}

// webhookAlerts emails the administrators when an outgoing webhook is paused (spec 0043),
// with the health alert email of tenancy.
type webhookAlerts struct{ tenancy *tenancy.Module }

func (w webhookAlerts) WebhookPausedTx(ctx context.Context, id uuid.UUID, name string) error {
	return w.tenancy.EnqueueHealthAlertsTx(ctx, tenancy.HealthAlert{
		InboxID: id, InboxName: name, Kind: tenancy.HealthAlertWebhookPaused,
	})
}

// webhookInboxes checks the inboxes a webhook filters by (spec 0043).
type webhookInboxes struct{ inboxes *inboxes.Module }

func (w webhookInboxes) Exists(ctx context.Context, id uuid.UUID) (bool, error) {
	_, err := w.inboxes.Get(ctx, id)
	if errors.Is(err, inboxes.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}
