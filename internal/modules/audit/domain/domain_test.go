package domain

import (
	"bytes"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestCursor_RoundTrip(t *testing.T) {
	c := Cursor{At: time.Date(2027, 1, 2, 3, 4, 5, 123456000, time.UTC), ID: uuid.New()}
	got, err := DecodeCursor(c.Encode())
	require.NoError(t, err)
	require.Equal(t, c, got)
	for _, bad := range []string{"", "!!", "bm90LWEtY3Vyc29y", "MTIzLm5vdC1hLXV1aWQ"} {
		_, err := DecodeCursor(bad)
		require.ErrorIs(t, err, ErrInvalidCursor, bad)
	}
}

func TestFilter_Validate(t *testing.T) {
	actions := map[string]string{"member.role_changed": "member"}
	require.NoError(t, Filter{Action: "member.role_changed", TargetType: "member"}.Validate(actions))
	err := Filter{Action: "member.flew", TargetType: "spaceship"}.Validate(actions)
	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	require.Len(t, ve.Fields, 2)
	now := time.Now()
	require.Error(t, Filter{From: now, To: now.Add(-time.Hour)}.Validate(actions))
}

func TestLimitAndRetention(t *testing.T) {
	require.Equal(t, DefaultLimit, Limit(0))
	require.Equal(t, MaxLimit, Limit(1000))
	require.Equal(t, 20, Limit(20))
	day := 24 * time.Hour
	require.Equal(t, 365*day, Retention(0))
	require.Equal(t, 30*day, Retention(5))
	require.Equal(t, 3650*day, Retention(99999))
}

func TestCSV_ChangesAndFormulas(t *testing.T) {
	var buf bytes.Buffer
	w, err := NewCSVWriter(&buf)
	require.NoError(t, err)
	require.NoError(t, w.Write(Entry{
		At: time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC), ActorType: "user", ActorLabel: "=HYPERLINK(1)", Action: "member.role_changed",
		TargetType: "member", TargetLabel: "Ana", IP: "203.0.113.0",
		Changes: map[string]Change{"role": {Old: "agent", New: "supervisor"}, "secret": {Secret: true}},
	}))
	require.NoError(t, w.Flush())
	require.Equal(t, "at,actor_type,actor_label,action,target_type,target_label,changes,ip,user_agent\n"+
		"2027-01-02T03:04:05Z,user,'=HYPERLINK(1),member.role_changed,member,Ana,role: agent → supervisor; secret: changed,203.0.113.0,\n", buf.String())
}
