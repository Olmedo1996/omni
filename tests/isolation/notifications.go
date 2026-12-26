package isolation

import (
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	njobs "github.com/Olmedo1996/omni/internal/modules/notifications/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/platform/config"
	"github.com/Olmedo1996/omni/internal/platform/credcrypt"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/tests/testkit"
)

var (
	pushOnce               sync.Once
	pushSrv                string
	vapidPublic, vapidPriv string
	browserKey             string
)

// fakePushService starts, once per test binary, a push service that takes every push, and
// the VAPID keys and browser key the world uses.
func fakePushService() string {
	pushOnce.Do(func() {
		pushSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusCreated)
		})).URL
		var err error
		if vapidPublic, vapidPriv, err = config.GenerateVAPID(); err != nil {
			panic(err)
		}
		k, err := ecdh.P256().GenerateKey(rand.Reader)
		if err != nil {
			panic(err)
		}
		browserKey = base64.RawURLEncoding.EncodeToString(k.PublicKey().Bytes())
	})
	return pushSrv
}

// configureNotifications turns browser pushes on, towards the fake push service.
func configureNotifications(c *config.Config) {
	fakePushService()
	c.Notifications.VAPIDPublicKey, c.Notifications.VAPIDPrivateKey = vapidPublic, vapidPriv
	c.Notifications.AllowAnyPushEndpoint = true
}

// pushEndpoint is the browser of the company's admin.
func pushEndpoint(c Company) string {
	return fakePushService() + "/push/" + c.Mark + "/" + c.ID.String()
}

func pushBody(endpoint string) map[string]any {
	fakePushService()
	return map[string]any{"endpoint": endpoint, "keys": map[string]any{
		"p256dh": browserKey, "auth": base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef")),
	}}
}

// notificationsModule registers the operations and jobs of spec 0030. Its tables are seeded
// with an unread notice of the admin about the company's conversation, the event it
// counted, the admin's preferences and sound settings, and a browser of the admin.
func notificationsModule() Module {
	notice := Ref(func(c Company) uuid.UUID { return c.NotificationID })
	reminder := Ref(func(c Company) uuid.UUID { return c.ReminderID })
	conv := Ref(func(c Company) uuid.UUID { return c.ConversationID })
	admin := Ref(func(c Company) uuid.UUID { return c.AdminID })
	media := map[string]any{"in_app": true, "email": false, "push": true}
	return Module{
		Name: "notifications",
		Seed: seedNotifications,
		Operations: []Operation{
			{ID: "listNotifications", Class: Tenant, Plain: map[string]string{"status": "all", "cursor": ""}},
			{ID: "countUnreadNotifications", Class: Tenant},
			{ID: "markNotificationRead", Class: Tenant, PathIDs: map[string]Ref{"id": notice}},
			{ID: "markNotificationUnread", Class: Tenant, PathIDs: map[string]Ref{"id": notice}},
			{ID: "markAllNotificationsRead", Class: Tenant},
			{ID: "getNotificationPreferences", Class: Tenant},
			{ID: "putNotificationPreferences", Class: Tenant, Body: func(Company) map[string]any {
				return map[string]any{
					"types": map[string]any{"assigned": media, "new_message": media, "new_conversation": media, "mention": media},
					"sound": map[string]any{"mode": "all", "always": true},
				}
			}},
			{ID: "getPushConfig", Class: Tenant},
			{ID: "subscribePush", Class: Tenant, Body: func(c Company) map[string]any {
				return pushBody(pushEndpoint(c) + "/new")
			}},
			{ID: "unsubscribePush", Class: Tenant, Body: func(c Company) map[string]any {
				return map[string]any{"endpoint": pushEndpoint(c)}
			}},
			// Spec 0052.
			{ID: "listConversationReminders", Class: Tenant, PathIDs: map[string]Ref{"id": conv}},
			{ID: "createReminder", Class: Tenant, PathIDs: map[string]Ref{"id": conv}, BodyIDs: map[string]Ref{"user_id": admin}, Body: func(Company) map[string]any {
				return map[string]any{"due_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339), "note": "llamar"}
			}},
			{ID: "listMyReminders", Class: Tenant, Plain: map[string]string{"status": "pending", "cursor": ""}},
			{ID: "updateReminder", Class: Tenant, PathIDs: map[string]Ref{"id": reminder}, Body: func(Company) map[string]any {
				return map[string]any{"note": "otra nota"}
			}},
			{ID: "deleteReminder", Class: Tenant, PathIDs: map[string]Ref{"id": reminder}},
		},
		Jobs: []Job{
			{Kind: "notifications.fanout", Class: TenantJob, NoEmail: true,
				Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
					actor, target := object.AdminID, object.AgentID
					return njobs.FanoutArgs{
						Tenant: argsTenant, EventKind: "assigned", ConversationID: object.ConversationID, EventID: id.New(),
						ActorType: "user", ActorID: &actor, TargetID: &target, At: time.Now().UTC(),
					}
				}},
			{Kind: "notifications.email", Class: TenantJob,
				Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
					return njobs.EmailArgs{Tenant: argsTenant, Notification: object.NotificationID, UnreadSince: object.NotificationSince}
				}},
			{Kind: "notifications.push", Class: TenantJob, NoEmail: true,
				Args: func(argsTenant uuid.UUID, object Company) river.JobArgs {
					return njobs.PushArgs{Tenant: argsTenant, Notification: object.NotificationID, Event: id.New()}
				}},
			// Global: the retention lists the companies, then works inside each one.
			{Kind: "notifications.sweep", Class: SystemJob},
			// Global: the reminders whose time came, company by company (spec 0052).
			{Kind: "notifications.reminders", Class: SystemJob},
		},
	}
}

// seedNotifications adds the notice, its event, the preferences, the sound settings and a
// browser subscription of the admin, encrypted like the API stores it.
func seedNotifications(e *testkit.Env, c *Company) {
	c.NotificationID = id.New()
	c.NotificationSince = time.Now().UTC().Truncate(time.Microsecond)
	event := id.New()
	e.Exec(`INSERT INTO notifications (id, tenant_id, user_id, conversation_id, inbox_id, reason, count, actor_type, actor_id,
		last_event_id, last_seq, unread_since, last_activity_at)
		VALUES ($1, $2, $3, $4, $5, 'assigned', 1, 'user', $6, $7, 0, $8, $8)`,
		c.NotificationID, c.ID, c.AdminID, c.ConversationID, c.InboxID, c.AgentID, event, c.NotificationSince)
	e.Exec(`INSERT INTO notification_events (tenant_id, user_id, event_id) VALUES ($1, $2, $3)`, c.ID, c.AdminID, event)
	e.Exec(`INSERT INTO notification_preferences (tenant_id, user_id, reason, in_app, email, push)
		VALUES ($1, $2, 'mention', true, true, true)`, c.ID, c.AdminID)
	e.Exec(`INSERT INTO notification_settings (tenant_id, user_id, sound_mode, sound_always) VALUES ($1, $2, 'mine', false)`, c.ID, c.AdminID)
	c.ReminderID = id.New()
	e.Exec(`INSERT INTO reminders (id, tenant_id, conversation_id, user_id, created_by, due_at, note, armed_at)
		VALUES ($1, $2, $3, $4, $4, now() + interval '1 day', $5, now())`, c.ReminderID, c.ID, c.ConversationID, c.AdminID, c.Mark+" llamar")

	endpoint := pushEndpoint(*c)
	hash := sha256.Sum256([]byte(endpoint))
	sub := uuid.NewSHA1(c.ID, hash[:])
	body := pushBody(endpoint)
	keys := body["keys"].(map[string]any)
	plain, err := json.Marshal(map[string]string{"Endpoint": endpoint, "P256DH": keys["p256dh"].(string), "Auth": keys["auth"].(string)})
	if err != nil {
		panic(err)
	}
	secret, keyID, err := e.Cfg.Keyring.Seal(plain, credcrypt.AAD(c.ID, sub, "notifications.push_subscription"))
	if err != nil {
		panic(err)
	}
	e.Exec(`INSERT INTO push_subscriptions (id, tenant_id, user_id, endpoint_hash, secret, key_id, user_agent)
		VALUES ($1, $2, $3, $4, $5, $6, 'chrome')`, sub, c.ID, c.AdminID, hash[:], secret, keyID)
}
