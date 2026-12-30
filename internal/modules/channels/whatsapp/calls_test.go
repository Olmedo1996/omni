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
