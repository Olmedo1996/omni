package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/assignments/domain"
)

var now = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

func ago(d time.Duration) *time.Time { t := now.Add(-d); return &t }

func cand(id byte, status domain.Status, seen *time.Time, load, inInbox int, last *time.Time) domain.Candidate {
	return domain.Candidate{
		Availability: domain.Availability{UserID: uuid.UUID{id}, Status: status, LastSeenAt: seen, LastAutoAssignedAt: last},
		Load:         load, InInbox: inInbox,
	}
}

func ids(cs []domain.Candidate) []byte {
	out := make([]byte, len(cs))
	for i, c := range cs {
		out[i] = c.UserID[0]
	}
	return out
}

func TestRankOrder(t *testing.T) {
	cs := []domain.Candidate{
		cand(1, domain.StatusOnline, ago(time.Second), 3, 1, nil),
		cand(2, domain.StatusOnline, ago(time.Second), 1, 1, ago(time.Minute)),
		cand(3, domain.StatusOnline, ago(time.Second), 1, 1, ago(time.Hour)),
		cand(4, domain.StatusOnline, ago(time.Second), 1, 1, nil),
		cand(5, domain.StatusOnline, ago(time.Second), 1, 1, nil),
	}
	got, reason := domain.Rank(cs, domain.Conversation{}, nil, now)
	require.Empty(t, reason)
	// Least load; then never received, by id; then who received longest ago.
	require.Equal(t, []byte{4, 5, 3, 2, 1}, ids(got))
}

func TestRankEligibility(t *testing.T) {
	limit := 2
	tests := []struct {
		name   string
		cands  []domain.Candidate
		conv   domain.Conversation
		max    *int
		want   []byte
		reason string
	}{
		{"busy, offline and disconnected do not receive", []domain.Candidate{
			cand(1, domain.StatusBusy, ago(time.Second), 0, 0, nil),
			cand(2, domain.StatusOffline, ago(time.Second), 0, 0, nil),
			cand(3, domain.StatusOnline, ago(2*time.Minute), 0, 0, nil),
			cand(4, domain.StatusOnline, nil, 0, 0, nil),
		}, domain.Conversation{}, nil, nil, domain.ReasonNobodyOnline},
		{"seen 90 s ago is still connected", []domain.Candidate{
			cand(1, domain.StatusOnline, ago(90*time.Second), 0, 0, nil),
		}, domain.Conversation{}, nil, []byte{1}, ""},
		{"no candidates", nil, domain.Conversation{}, nil, nil, domain.ReasonNobodyOnline},
		{"the limit counts the inbox, not the company", []domain.Candidate{
			cand(1, domain.StatusOnline, ago(time.Second), 9, 1, nil),
			cand(2, domain.StatusOnline, ago(time.Second), 2, 2, nil),
		}, domain.Conversation{}, &limit, []byte{1}, ""},
		{"all at the limit", []domain.Candidate{
			cand(1, domain.StatusOnline, ago(time.Second), 2, 2, nil),
		}, domain.Conversation{}, &limit, nil, domain.ReasonAllAtLimit},
		{"team members only", []domain.Candidate{
			cand(1, domain.StatusOnline, ago(time.Second), 0, 0, nil),
			cand(2, domain.StatusOnline, ago(time.Second), 5, 0, nil),
		}, domain.Conversation{Team: true, TeamAuto: true, TeamMembers: []uuid.UUID{{2}}}, nil, []byte{2}, ""},
		{"team without connected members", []domain.Candidate{
			cand(1, domain.StatusOnline, ago(time.Second), 0, 0, nil),
		}, domain.Conversation{Team: true, TeamAuto: true, TeamMembers: []uuid.UUID{{2}}}, nil, nil, domain.ReasonNobodyOnline},
		{"team that does not share", []domain.Candidate{
			cand(1, domain.StatusOnline, ago(time.Second), 0, 0, nil),
		}, domain.Conversation{Team: true, TeamMembers: []uuid.UUID{{1}}}, nil, nil, domain.ReasonTeamDisabled},
		{"who returned it does not get it back", []domain.Candidate{
			cand(1, domain.StatusOnline, ago(time.Second), 0, 0, nil),
			cand(2, domain.StatusOnline, ago(time.Second), 4, 0, nil),
		}, domain.Conversation{ReturnedBy: &uuid.UUID{1}}, nil, []byte{2}, ""},
		{"only who returned it", []domain.Candidate{
			cand(1, domain.StatusOnline, ago(time.Second), 0, 0, nil),
		}, domain.Conversation{ReturnedBy: &uuid.UUID{1}}, nil, nil, domain.ReasonOnlyPreviousOwner},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, reason := domain.Rank(tt.cands, tt.conv, tt.max, now)
			require.Equal(t, tt.reason, reason)
			require.Equal(t, len(tt.want), len(got))
			if len(tt.want) > 0 {
				require.Equal(t, tt.want, ids(got))
			}
		})
	}
}

func TestRankDoesNotChangeInput(t *testing.T) {
	cs := []domain.Candidate{
		cand(2, domain.StatusOnline, ago(time.Second), 1, 0, nil),
		cand(1, domain.StatusBusy, ago(time.Second), 0, 0, nil),
	}
	_, _ = domain.Rank(cs, domain.Conversation{}, nil, now)
	require.Equal(t, []byte{2, 1}, ids(cs))
}

func TestKeepsReopened(t *testing.T) {
	require.True(t, domain.Availability{Status: domain.StatusBusy, LastSeenAt: ago(time.Second)}.KeepsReopened(now))
	require.False(t, domain.Availability{Status: domain.StatusOffline, LastSeenAt: ago(time.Second)}.KeepsReopened(now))
	require.False(t, domain.Availability{Status: domain.StatusOnline, LastSeenAt: ago(time.Hour)}.KeepsReopened(now))
}

func TestUnderLimit(t *testing.T) {
	five := 5
	require.True(t, domain.UnderLimit(100, nil))
	require.True(t, domain.UnderLimit(4, &five))
	require.False(t, domain.UnderLimit(5, &five))
}
