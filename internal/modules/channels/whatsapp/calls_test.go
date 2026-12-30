package whatsapp_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp"
	"github.com/Olmedo1996/omni/internal/modules/channels/whatsapp/whatsapptest"
)

var callNumber = whatsapptest.Number{PhoneNumberID: "100000000000001", BusinessAccountID: "200000000000001", DisplayPhoneNumber: "15550100001"}

func TestParse_CallConnect(t *testing.T) {
	body := whatsapptest.CallWebhook(callNumber, whatsapptest.Call{
		ID: "wacid.1", From: "5491155550000", Name: "Beto", Event: "connect", SDP: "v=0\r\no=- 1 1 IN IP4 0.0.0.0\r\n",
	})
	evs, err := whatsapp.Parse(body)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	ev := evs[0]
	require.Equal(t, channels.KindCall, ev.Kind)
	require.Equal(t, "wacid.1:connect", ev.EventID)
	require.Equal(t, "100000000000001", ev.AccountRef)
	require.Equal(t, "+5491155550000", ev.ContactPhone)
	require.Equal(t, "Beto", ev.ContactName)
	require.NotNil(t, ev.Call)
	require.Equal(t, channels.CallConnect, ev.Call.Event)
	require.Equal(t, channels.CallInbound, ev.Call.Direction)
	require.Contains(t, ev.Call.SDP, "v=0")
}

func TestParse_CallTerminate(t *testing.T) {
	start := time.Unix(1_800_000_000, 0)
	body := whatsapptest.CallWebhook(callNumber, whatsapptest.Call{
		ID: "wacid.2", From: "5491155550000", Event: "terminate", Status: "COMPLETED",
		Start: start, End: start.Add(42 * time.Second), Duration: 42,
	})
	evs, err := whatsapp.Parse(body)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	c := evs[0].Call
	require.Equal(t, "wacid.2:terminate", evs[0].EventID)
	require.Equal(t, channels.CallTerminate, c.Event)
	require.Equal(t, "COMPLETED", c.Status)
	require.Equal(t, 42, c.Duration)
	require.NotNil(t, c.StartedAt)
	require.NotNil(t, c.EndedAt)
	require.Equal(t, start.Add(42*time.Second).Unix(), c.EndedAt.Unix())
}

func TestParse_CallConnectWithoutOfferIsDropped(t *testing.T) {
	body := whatsapptest.CallWebhook(callNumber, whatsapptest.Call{ID: "wacid.3", From: "5491155550000", Event: "connect"})
	evs, err := whatsapp.Parse(body)
	require.NoError(t, err)
	require.Empty(t, evs)
}

func TestParse_OutboundCallAnswerAndStates(t *testing.T) {
	at := time.Unix(1_800_000_000, 0)
	body := whatsapptest.CallWebhook(callNumber, whatsapptest.Call{
		ID: "wacid.OUT1", From: "5491155550000", Outbound: true, Event: "connect", SDP: "v=0\r\no=- 2 2 IN IP4 0.0.0.0\r\n", At: at,
	})
	evs, err := whatsapp.Parse(body)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	require.Equal(t, channels.CallOutbound, evs[0].Call.Direction)
	require.Equal(t, "+5491155550000", evs[0].ContactPhone, "the customer is the callee")
	require.Contains(t, evs[0].Call.SDP, "v=0")

	for _, state := range []string{"RINGING", "ACCEPTED", "REJECTED"} {
		evs, err := whatsapp.Parse(whatsapptest.CallStatusWebhook(callNumber, "wacid.OUT1", "5491155550000", state, at))
		require.NoError(t, err)
		require.Len(t, evs, 1, state)
		require.Equal(t, channels.CallStatus, evs[0].Call.Event)
		require.Equal(t, state, evs[0].Call.Status)
		require.Equal(t, channels.CallOutbound, evs[0].Call.Direction)
	}
}

func TestParse_CallPermissionReply(t *testing.T) {
	at := time.Unix(1_800_000_000, 0)
	fake := whatsapptest.New(nil, callNumber)
	accept := fake.PermissionReplyWebhook(callNumber, whatsapptest.PermissionReply{
		WAMID: "wamid.R1", From: "5491155550000", Name: "Beto", Accept: true, Context: "wamid.Q1", At: at,
	})
	evs, err := whatsapp.Parse(accept)
	require.NoError(t, err)
	require.Len(t, evs, 1)
	c := evs[0].Call
	require.Equal(t, channels.KindCall, evs[0].Kind)
	require.Equal(t, channels.CallPermission, c.Event)
	require.Equal(t, "accept", c.Status)
	require.False(t, c.Permanent)
	require.NotNil(t, c.ExpiresAt)
	require.Equal(t, at.Add(7*24*time.Hour).Unix(), c.ExpiresAt.Unix())
	require.Empty(t, evs[0].MessageID, "the answer is not a message of the conversation")

	permanent := fake.PermissionReplyWebhook(callNumber, whatsapptest.PermissionReply{
		WAMID: "wamid.R2", From: "5491155550000", Accept: true, Permanent: true, At: at,
	})
	evs, err = whatsapp.Parse(permanent)
	require.NoError(t, err)
	require.True(t, evs[0].Call.Permanent)
	require.Nil(t, evs[0].Call.ExpiresAt)

	reject := fake.PermissionReplyWebhook(callNumber, whatsapptest.PermissionReply{WAMID: "wamid.R3", From: "5491155550000", At: at})
	evs, err = whatsapp.Parse(reject)
	require.NoError(t, err)
	require.Equal(t, "reject", evs[0].Call.Status)
}
