package domain_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/realtime/domain"
)

func TestEventValidate(t *testing.T) {
	ok := domain.Event{Type: domain.MessageCreated, TenantID: uuid.New(), InboxID: uuid.New(), ConversationID: uuid.New()}
	require.NoError(t, ok.Validate())
	for name, e := range map[string]domain.Event{
		"unknown type": {Type: "x", TenantID: ok.TenantID, InboxID: ok.InboxID, ConversationID: ok.ConversationID},
		"no tenant":    {Type: ok.Type, InboxID: ok.InboxID, ConversationID: ok.ConversationID},
		"no inbox":     {Type: ok.Type, TenantID: ok.TenantID, ConversationID: ok.ConversationID},
		"resync":       {Type: domain.Resync, TenantID: ok.TenantID, InboxID: ok.InboxID, ConversationID: ok.ConversationID},
	} {
		require.ErrorIs(t, e.Validate(), domain.ErrInvalid, name)
	}
}

// The frame a client gets never carries the company.
func TestClientJSONOmitsTenant(t *testing.T) {
	e := domain.Event{Type: domain.MessageCreated, TenantID: uuid.New(), InboxID: uuid.New(), ConversationID: uuid.New(), Seq: 7, At: time.Unix(1, 0).UTC()}
	var m map[string]any
	require.NoError(t, json.Unmarshal(e.ClientJSON(), &m))
	require.NotContains(t, m, "tenant_id")
	require.EqualValues(t, 1, m["v"])
	require.EqualValues(t, 7, m["seq"])
	require.NotContains(t, string(domain.Event{Type: domain.Resync}.ClientJSON()), "conversation_id")
}

// Spec 0023: the health event names an inbox and no conversation.
func TestInboxHealthChanged(t *testing.T) {
	tenant, inbox := uuid.New(), uuid.New()
	e := domain.Event{Type: domain.InboxHealthChanged, TenantID: tenant, InboxID: inbox, At: time.Unix(1, 0).UTC()}
	require.NoError(t, e.Validate())
	var m map[string]any
	require.NoError(t, json.Unmarshal(e.ClientJSON(), &m))
	require.Equal(t, inbox.String(), m["inbox_id"])
	require.NotContains(t, m, "conversation_id")
	require.NotContains(t, m, "tenant_id")

	withConv := e
	withConv.ConversationID = uuid.New()
	require.ErrorIs(t, withConv.Validate(), domain.ErrInvalid)
	noInbox := e
	noInbox.InboxID = uuid.Nil
	require.ErrorIs(t, noInbox.Validate(), domain.ErrInvalid)
	noConv := domain.Event{Type: domain.MessageCreated, TenantID: tenant, InboxID: inbox}
	require.ErrorIs(t, noConv.Validate(), domain.ErrInvalid)
}
