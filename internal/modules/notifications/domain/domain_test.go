package domain_test

import (
	"encoding/base64"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/Olmedo1996/omni/internal/modules/notifications/domain"
)

func TestTargets(t *testing.T) {
	ana, bob, cris := uuid.New(), uuid.New(), uuid.New()
	conv := domain.Conversation{ID: uuid.New(), InboxID: uuid.New()}
	owned := conv
	owned.AssigneeID = &bob
	blocked := owned
	blocked.ContactBlocked = true

	cases := []struct {
		name    string
		e       domain.Event
		c       domain.Conversation
		members []uuid.UUID
		want    []domain.Target
	}{
		{"new conversation without owner: the inbox members", domain.Event{Kind: domain.EventCreated, ActorType: "contact"}, conv,
			[]uuid.UUID{ana, bob, ana}, []domain.Target{{ana, domain.ReasonNewConversation}, {bob, domain.ReasonNewConversation}}},
		{"new conversation with owner: nobody", domain.Event{Kind: domain.EventCreated, ActorType: "contact"}, owned, []uuid.UUID{ana}, nil},
		{"assigned by someone else", domain.Event{Kind: domain.EventAssigned, ActorType: "user", ActorID: &ana, TargetID: &bob}, owned, nil,
			[]domain.Target{{bob, domain.ReasonAssigned}}},
		{"took it yourself", domain.Event{Kind: domain.EventAssigned, ActorType: "user", ActorID: &bob, TargetID: &bob}, owned, nil, nil},
		{"auto assigned", domain.Event{Kind: domain.EventAutoAssign, ActorType: "system", TargetID: &bob}, owned, nil,
			[]domain.Target{{bob, domain.ReasonAssigned}}},
		{"customer message: the owner", domain.Event{Kind: domain.EventMessage, ActorType: "contact", Seq: 3}, owned, nil,
			[]domain.Target{{bob, domain.ReasonNewMessage}}},
		{"own message: nobody", domain.Event{Kind: domain.EventMessage, ActorType: "user", ActorID: &bob}, owned, nil, nil},
		{"message without owner: nobody", domain.Event{Kind: domain.EventMessage, ActorType: "contact"}, conv, nil, nil},
		{"blocked contact: nobody", domain.Event{Kind: domain.EventMessage, ActorType: "contact"}, blocked, nil, nil},
		{"order paid by the provider: the owner", domain.Event{Kind: domain.EventOrderPaid, ActorType: "system"}, owned, nil,
			[]domain.Target{{bob, domain.ReasonOrderPaid}}},
		{"order marked paid by someone else: the owner", domain.Event{Kind: domain.EventOrderPaid, ActorType: "user", ActorID: &cris}, owned, nil,
			[]domain.Target{{bob, domain.ReasonOrderPaid}}},
		{"order marked paid by the owner: nobody", domain.Event{Kind: domain.EventOrderPaid, ActorType: "user", ActorID: &bob}, owned, nil, nil},
		{"order paid without owner: nobody", domain.Event{Kind: domain.EventOrderPaid, ActorType: "system"}, conv, []uuid.UUID{ana}, nil},
		{"system message: nobody", domain.Event{Kind: domain.EventMessage, ActorType: "system"}, owned, nil, nil},
		{"note: only the mentioned, never the author", domain.Event{Kind: domain.EventMessage, ActorType: "user", ActorID: &ana, Note: true,
			Mentions: []uuid.UUID{cris, ana, cris}}, blocked, nil, []domain.Target{{cris, domain.ReasonMention}}},
		{"missed SLA with owner: only the owner", domain.Event{Kind: domain.EventSLAMissed, ActorType: "system"}, owned,
			[]uuid.UUID{ana}, []domain.Target{{bob, domain.ReasonSLAMissed}}},
		{"missed SLA without owner: the leads of the inbox", domain.Event{Kind: domain.EventSLAMissed, ActorType: "system"}, conv,
			[]uuid.UUID{ana, cris}, []domain.Target{{ana, domain.ReasonSLAMissed}, {cris, domain.ReasonSLAMissed}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, domain.Targets(tc.e, tc.c, tc.members))
		})
	}
}

func TestPreferencesAndReason(t *testing.T) {
	p := domain.MergePreferences(domain.Preferences{domain.ReasonNewConversation: {InApp: true}, "bogus": {Email: true}})
	assert.True(t, p[domain.ReasonNewConversation].InApp)
	assert.True(t, p[domain.ReasonAssigned].Email, "defaults kept")
	assert.NotContains(t, p, domain.Reason("bogus"))
	assert.False(t, domain.DefaultPreferences()[domain.ReasonNewConversation].Any())

	assert.True(t, domain.KeepsReason(domain.ReasonAssigned, domain.ReasonNewMessage, true))
	assert.True(t, domain.KeepsReason(domain.ReasonSLAMissed, domain.ReasonNewMessage, true))
	assert.False(t, domain.KeepsReason(domain.ReasonAssigned, domain.ReasonNewMessage, false))
	assert.False(t, domain.KeepsReason(domain.ReasonNewMessage, domain.ReasonMention, true))
	assert.True(t, domain.ValidSoundMode("all"))
	assert.False(t, domain.ValidSoundMode("loud"))
}

func TestValidateSubscription(t *testing.T) {
	enc := base64.RawURLEncoding
	key := make([]byte, 65)
	key[0] = 4
	good := domain.Subscription{
		Endpoint: "https://fcm.googleapis.com/fcm/send/abc", P256DH: enc.EncodeToString(key), Auth: enc.EncodeToString(make([]byte, 16)),
	}
	assert.NoError(t, domain.ValidateSubscription(good, false))
	for _, ep := range []string{
		"https://updates.push.services.mozilla.com/wpush/v2/x", "https://wns2-par02p.notify.windows.com/w/?token=x",
		"https://web.push.apple.com/abc",
	} {
		s := good
		s.Endpoint = ep
		assert.NoError(t, domain.ValidateSubscription(s, false), ep)
	}
	for _, ep := range []string{
		"http://fcm.googleapis.com/x", "https://fcm.googleapis.com:8443/x", "https://evil.example.com/x",
		"https://fcm.googleapis.com.evil.example.com/x", "https://user@fcm.googleapis.com/x", "https://127.0.0.1/x",
	} {
		s := good
		s.Endpoint = ep
		assert.ErrorIs(t, domain.ValidateSubscription(s, false), domain.ErrInvalidEndpoint, ep)
	}
	local := good
	local.Endpoint = "http://127.0.0.1:9999/push"
	assert.NoError(t, domain.ValidateSubscription(local, true), "any host for local trials")
	bad := good
	bad.P256DH = enc.EncodeToString(key[:33])
	assert.ErrorIs(t, domain.ValidateSubscription(bad, false), domain.ErrInvalidEndpoint)
	bad = good
	bad.Auth = "!!"
	assert.ErrorIs(t, domain.ValidateSubscription(bad, false), domain.ErrInvalidEndpoint)

	assert.Equal(t, "Edge", domain.BrowserFamily("Mozilla/5.0 Chrome/120 Safari/537 Edg/120"))
	assert.Equal(t, "Chrome", domain.BrowserFamily("Mozilla/5.0 Chrome/120 Safari/537"))
	assert.Equal(t, "Safari", domain.BrowserFamily("Mozilla/5.0 Version/17 Safari/605"))
}
