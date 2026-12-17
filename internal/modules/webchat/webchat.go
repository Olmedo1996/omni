// Package webchat is the public API of the web chat widget module (spec 0028): the widget a
// company puts on its site, its visitors and their sessions, and the settings the admins
// edit. Other modules import only this package.
package webchat

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Olmedo1996/omni/internal/modules/assignments"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/modules/webchat/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/webchat/app"
	"github.com/Olmedo1996/omni/internal/modules/webchat/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Errors of the module.
var (
	ErrNotFound        = domain.ErrNotFound
	ErrBadKey          = domain.ErrBadKey
	ErrVersionConflict = domain.ErrVersionConflict
)

// Settings are the settings of a widget.
type Settings = domain.Settings

// Deps are what the module needs.
type Deps struct {
	Pool          *pgxpool.Pool
	Logger        *slog.Logger
	Integrations  *integrations.Module
	Inboxes       *inboxes.Module
	Contacts      *contacts.Module
	Conversations *conversations.Module
	Identity      *identity.Module
	// Assignments, when set, limits the people the widget shows to those who receive.
	Assignments *assignments.Module
	Clock       clock.Clock
}

// Module wires the use cases and adapters of the web chat widget.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
}

// New wires the module.
func New(d Deps) *Module {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	runner := tx.NewRunner(d.Pool, d.Logger)
	return &Module{logger: d.Logger, svc: app.NewService(app.Deps{
		Tx: runner, Repo: postgres.Repo{},
		Connections:   connectionsAdapter{d.Integrations},
		Inboxes:       inboxesAdapter{d.Inboxes},
		Agents:        agentsAdapter{assignments: d.Assignments, identity: d.Identity},
		Contacts:      contactsAdapter{d.Contacts},
		Conversations: conversationsAdapter{d.Conversations},
		Typing:        typingAdapter{},
		Admin:         adminAdapter{},
		Panel:         panelAdapter{inboxes: d.Inboxes, integrations: d.Integrations, tx: runner},
		Clock:         d.Clock, IDs: id.Random{}, Logger: d.Logger,
	})}
}

// PurgeStale deletes the visitors of every company that expired or were revoked more than
// 30 days ago and returns how many (the daily job calls it).
func (m *Module) PurgeStale(ctx context.Context) (int64, error) { return m.svc.PurgeStale(ctx) }

// Deliverer is the outbound side of the widget: the visitor reads the agent's message from
// the conversation (by the socket or the next fetch), so nothing goes over the network and
// the message counts as sent at once.
type Deliverer struct{}

var _ conversations.Deliverer = Deliverer{}

// Deliver accepts the message; the provider id is "w:" and the message id.
func (Deliverer) Deliver(_ context.Context, r conversations.DeliveryRequest) (string, error) {
	if r.Template != nil {
		return "", &conversations.PermanentError{Code: "invalid_template"} // the widget has no templates
	}
	return "w:" + r.MessageID.String(), nil
}
