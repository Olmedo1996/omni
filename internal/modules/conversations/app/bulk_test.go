package app

import (
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

func TestNormalizeBulk(t *testing.T) {
	ids := []uuid.UUID{uuid.New(), uuid.New()}
	ok := func(a BulkAction) BulkRequest {
		return BulkRequest{IdempotencyKey: " k ", Conversations: ids, Action: a}
	}

	r, err := normalizeBulk(ok(BulkAction{Type: domain.BulkAddTags, Tags: []string{" Envío ", "envío", "VIP"}}))
	require.NoError(t, err)
	require.Equal(t, "k", r.IdempotencyKey)
	require.Equal(t, []string{"envío", "vip"}, r.Action.Tags)

	tooMany := make([]uuid.UUID, domain.MaxBulkConversations+1)
	for i := range tooMany {
		tooMany[i] = uuid.New()
	}
	_, err = normalizeBulk(BulkRequest{IdempotencyKey: "k", Conversations: tooMany, Action: BulkAction{Type: domain.BulkResolve}})
	require.ErrorIs(t, err, domain.ErrTooManyConversations)

	for name, r := range map[string]BulkRequest{
		"no key":        {Conversations: ids, Action: BulkAction{Type: domain.BulkResolve}},
		"none":          {IdempotencyKey: "k", Action: BulkAction{Type: domain.BulkResolve}},
		"repeated":      {IdempotencyKey: "k", Conversations: []uuid.UUID{ids[0], ids[0]}, Action: BulkAction{Type: domain.BulkResolve}},
		"unknown type":  ok(BulkAction{Type: "delete"}),
		"no tags":       ok(BulkAction{Type: domain.BulkRemoveTags}),
		"bad priority":  ok(BulkAction{Type: domain.BulkSetPriority, Priority: "very"}),
		"macro without": ok(BulkAction{Type: domain.BulkApplyMacro}),
	} {
		_, err := normalizeBulk(r)
		var ve *domain.BulkValidationError
		require.ErrorAs(t, err, &ve, name)
	}
}

func TestBulkHashSeesOrderAndAction(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	base := BulkRequest{Conversations: []uuid.UUID{a, b}, Action: BulkAction{Type: domain.BulkResolve}}
	require.Equal(t, bulkHash(base), bulkHash(base))
	swapped := base
	swapped.Conversations = []uuid.UUID{b, a}
	require.NotEqual(t, bulkHash(base), bulkHash(swapped))
	other := base
	other.Action.Type = domain.BulkReopen
	require.NotEqual(t, bulkHash(base), bulkHash(other))
}

func TestBulkReason(t *testing.T) {
	for err, want := range map[error]string{
		domain.ErrNotFound:          domain.ReasonNotFound,
		domain.ErrForbidden:         domain.ReasonNotOwner,
		domain.ErrInvalidTransition: domain.ReasonInvalidTransition,
		domain.ErrActiveExists:      domain.ReasonActiveExists,
		domain.ErrNotAssignable:     domain.ReasonNotInboxMember,
		domain.ErrUnknownTeam:       domain.ReasonTeamNotFound,
		domain.ErrInvalidTags:       domain.ReasonTagsLimit,
		domain.ErrVersionConflict:   domain.ReasonChanged,
	} {
		require.Equal(t, want, bulkReason(fmt.Errorf("wrapped: %w", err)))
	}
	require.Empty(t, bulkReason(errors.New("database down")), "anything else stops the operation")
}
