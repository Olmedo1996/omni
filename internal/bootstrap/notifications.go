package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/notifications"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// notificationModules are the modules the notifications directory reads.
type notificationModules struct {
	conversations *conversations.Module
	contacts      *contacts.Module
	inboxes       *inboxes.Module
	tenancy       *tenancy.Module
	identity      *identity.Module
}

// notificationPusher builds the browser push sender, or nil without VAPID keys.
func notificationPusher(cfg config.Config) (notifications.Pusher, error) {
	n := cfg.Notifications
	if !n.PushConfigured() {
		return nil, nil //nolint:nilnil // no keys: no push
	}
	p, err := notifications.NewPusher(n.VAPIDPublicKey, n.VAPIDPrivateKey, cfg.Auth.PublicOrigin(), n.AllowAnyPushEndpoint)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: %w", err)
	}
	return p, nil
}

// buildNotifications builds the notifications module (spec 0030) and connects it to the
// conversations module. mailer and pusher are nil where no email or push is sent.
func buildNotifications(cfg config.Config, pool *pgxpool.Pool, inserter *jobs.Client, logger *slog.Logger, mods notificationModules, mailer notifications.Mailer, pusher notifications.Pusher) *notifications.Module {
	d := notifications.Deps{
		Pool: pool, Logger: logger, Directory: notificationDirectory(mods), Mailer: mailer, Pusher: pusher,
		PublicURL: cfg.Auth.PublicOrigin(), EmailDelay: cfg.Notifications.EmailDelay,
		AnyPushHost: cfg.Notifications.AllowAnyPushEndpoint,
	}
	if inserter != nil {
		d.Jobs = inserter
	}
	if cfg.Keyring != nil {
		d.Sealer = cfg.Keyring
	}
	n := notifications.New(d)
	mods.conversations.UseNotifier(n.Notifier())
	return n
}

// notificationDirectory is the notifications.Directory over the other modules. Every
// method runs in the transaction of ctx, as a job or a request of the company.
type notificationDirectory notificationModules

var _ notifications.Directory = notificationDirectory{}

func (d notificationDirectory) Conversation(ctx context.Context, id uuid.UUID) (notifications.Conversation, error) {
	list, err := d.conversations.ByIDs(ctx, []uuid.UUID{id})
	if err != nil {
		return notifications.Conversation{}, err
	}
	if len(list) == 0 {
		return notifications.Conversation{}, notifications.ErrNotFound
	}
	c := list[0]
	blocked, err := d.contacts.IsBlocked(ctx, c.ContactID)
	if errors.Is(err, contacts.ErrNotFound) {
		blocked, err = false, nil
	}
	if err != nil {
		return notifications.Conversation{}, err
	}
	return notifications.Conversation{ID: c.ID, InboxID: c.InboxID, AssigneeID: c.AssigneeID, ContactBlocked: blocked, LastIncomingSeq: c.LastIncomingSeq}, nil
}

func (d notificationDirectory) Briefs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]notifications.Brief, error) {
	list, err := d.conversations.ByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]notifications.Brief, len(list))
	for _, c := range list {
		out[c.ID] = notifications.Brief{Number: c.Number, ContactID: c.ContactID, InboxID: c.InboxID}
	}
	return out, nil
}

func (d notificationDirectory) Access(ctx context.Context, user uuid.UUID) (notifications.Access, bool, error) {
	roles, err := d.tenancy.RolesByUsersTx(ctx, []uuid.UUID{user})
	if err != nil {
		return notifications.Access{}, false, err
	}
	role, ok := roles[user]
	if !ok {
		return notifications.Access{}, false, nil
	}
	if role == tenancy.RoleAdmin {
		return notifications.Access{All: true}, true, nil
	}
	ids, err := d.inboxes.VisibleIDs(ctx, user, false)
	if err != nil {
		return notifications.Access{}, false, err
	}
	return notifications.Access{Inboxes: ids}, true, nil
}

func (d notificationDirectory) InboxMembers(ctx context.Context, inbox uuid.UUID) ([]uuid.UUID, error) {
	return d.inboxes.MemberUserIDs(ctx, inbox)
}

func (d notificationDirectory) InboxLeads(ctx context.Context, inbox uuid.UUID) ([]uuid.UUID, error) {
	members, err := d.inboxes.MemberUserIDs(ctx, inbox)
	if err != nil || len(members) == 0 {
		return nil, err
	}
	roles, err := d.tenancy.RolesByUsersTx(ctx, members)
	if err != nil {
		return nil, err
	}
	var out []uuid.UUID
	for _, u := range members {
		if r := roles[u]; r == tenancy.RoleAdmin || r == tenancy.RoleSupervisor {
			out = append(out, u)
		}
	}
	return out, nil
}

func (d notificationDirectory) Recipient(ctx context.Context, user uuid.UUID) (notifications.Recipient, error) {
	users, err := d.identity.UsersByIDsTx(ctx, []uuid.UUID{user})
	if err != nil {
		return notifications.Recipient{}, err
	}
	u, ok := users[user]
	if !ok {
		return notifications.Recipient{}, notifications.ErrNotFound
	}
	return notifications.Recipient{Email: u.Email, Name: u.DisplayName, Locale: u.Locale, Verified: u.EmailVerified}, nil
}

func (d notificationDirectory) ContactName(ctx context.Context, contact uuid.UUID) (string, error) {
	c, err := d.contacts.Get(ctx, contact)
	if err != nil {
		return "", err
	}
	for _, v := range []*string{c.Name, c.Phone, c.Email} {
		if v != nil && *v != "" {
			return *v, nil
		}
	}
	return "", nil
}

func (d notificationDirectory) InboxName(ctx context.Context, inbox uuid.UUID) (string, error) {
	in, err := d.inboxes.Get(ctx, inbox)
	if err != nil {
		return "", err
	}
	return in.Name, nil
}

func (d notificationDirectory) TenantName(ctx context.Context, tenant uuid.UUID) (string, error) {
	return d.tenancy.TenantNameTx(ctx, tenant)
}
