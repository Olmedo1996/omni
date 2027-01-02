package channels_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/channels"
)

var (
	secret = []byte("0123456789abcdef0123")
	now    = time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	body   = []byte(`{"events":[]}`)
)

func TestSignAndVerify(t *testing.T) {
	sig := channels.Sign(secret, now, body)
	require.NoError(t, channels.Verify(secret, sig, now.Format(time.RFC3339), body, now, 5*time.Minute))
}

func TestVerifyRejects(t *testing.T) {
	ts := now.Format(time.RFC3339)
	sig := channels.Sign(secret, now, body)
	cases := map[string]struct {
		secret []byte
		sig    string
		ts     string
		body   []byte
		at     time.Time
		want   error
	}{
		"tampered body": {secret, sig, ts, []byte(`{"events":[1]}`), now, channels.ErrBadSignature},
		"wrong secret":  {[]byte("another-secret-another"), sig, ts, body, now, channels.ErrBadSignature},
		"no signature":  {secret, "", ts, body, now, channels.ErrBadSignature},
		"garbage":       {secret, "v1=zz", ts, body, now, channels.ErrBadSignature},
		"bad timestamp": {secret, sig, "yesterday", body, now, channels.ErrBadTimestamp},
		"too old":       {secret, sig, ts, body, now.Add(6 * time.Minute), channels.ErrStaleTimestamp},
		"from future":   {secret, sig, ts, body, now.Add(-6 * time.Minute), channels.ErrStaleTimestamp},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, channels.Verify(c.secret, c.sig, c.ts, c.body, c.at, 5*time.Minute), c.want)
		})
	}
}

func TestSignedTimestampCannotBeSwapped(t *testing.T) {
	// The signature covers the timestamp: replaying an old body with a fresh header fails.
	old := now.Add(-time.Hour)
	sig := channels.Sign(secret, old, body)
	require.ErrorIs(t, channels.Verify(secret, sig, now.Format(time.RFC3339), body, now, 5*time.Minute), channels.ErrBadSignature)
}

func TestInboundEventValidate(t *testing.T) {
	ok := channels.InboundEvent{EventID: "e1", Kind: channels.KindMessage, ContactRef: "c1", MessageID: "m1", Text: "hi", OccurredAt: now}
	require.NoError(t, ok.Validate())
	for name, mut := range map[string]func(*channels.InboundEvent){
		"no event id":    func(e *channels.InboundEvent) { e.EventID = "" },
		"no kind":        func(e *channels.InboundEvent) { e.Kind = "" },
		"unknown kind":   func(e *channels.InboundEvent) { e.Kind = "teleport" },
		"no contact":     func(e *channels.InboundEvent) { e.ContactRef = "" },
		"message no id":  func(e *channels.InboundEvent) { e.MessageID = "" },
		"status no ref":  func(e *channels.InboundEvent) { e.Kind = channels.KindStatus; e.MessageID = ""; e.Status = "delivered" },
		"bad status":     func(e *channels.InboundEvent) { e.Kind = channels.KindStatus; e.Status = "exploded" },
		"no time":        func(e *channels.InboundEvent) { e.OccurredAt = time.Time{} },
		"event id large": func(e *channels.InboundEvent) { e.EventID = string(make([]byte, 300)) },
		"media no ref":   func(e *channels.InboundEvent) { e.Media = []channels.InboundMedia{{Filename: "a.pdf"}} },
		"media negative": func(e *channels.InboundEvent) { e.Media = []channels.InboundMedia{{Ref: "f", Size: -1}} },
		"too much media": func(e *channels.InboundEvent) {
			e.Media = make([]channels.InboundMedia, channels.MaxMedia+1)
			for i := range e.Media {
				e.Media[i].Ref = "f"
			}
		},
		"bad location": func(e *channels.InboundEvent) { e.Location = &channels.InboundLocation{Latitude: 91} },
		"up to with id": func(e *channels.InboundEvent) {
			e.Kind, e.Status, e.UpTo = channels.KindStatus, channels.StatusRead, true
		},
		"up to failed": func(e *channels.InboundEvent) {
			e.Kind, e.Status, e.UpTo, e.MessageID = channels.KindStatus, channels.StatusFailed, true, ""
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := ok
			mut(&e)
			require.Error(t, e.Validate())
		})
	}
}

// Spec 0081: a report up to a time has no message id and only delivered or read.
func TestInboundEventUpTo(t *testing.T) {
	e := channels.InboundEvent{EventID: "c1:read:1", Kind: channels.KindStatus, ContactRef: "c1", Status: channels.StatusRead, UpTo: true, OccurredAt: now}
	require.NoError(t, e.Validate())
	e.Status = channels.StatusDelivered
	require.NoError(t, e.Validate())
}

func TestNewLocation(t *testing.T) {
	l := channels.NewLocation(-34.6, -58.38, "  Obelisco ", "Av. 9 de Julio")
	require.NotNil(t, l)
	require.Equal(t, "Obelisco", l.Name, "trimmed")
	require.Equal(t, "Av. 9 de Julio", l.Address)
	long := channels.NewLocation(0, 0, strings.Repeat("a", 400), "")
	require.NotNil(t, long)
	require.Len(t, long.Name, channels.MaxLocationField, "cut to the limit")
	for _, c := range [][2]float64{{91, 0}, {-91, 0}, {0, 181}, {0, -181}} {
		require.Nil(t, channels.NewLocation(c[0], c[1], "", ""), c)
	}
}
