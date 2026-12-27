package domain_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/deals/domain"
)

func ptr[T any](v T) *T { return &v }

func TestStages(t *testing.T) {
	def := domain.NormalizeStages(domain.DefaultStages(true))
	require.NoError(t, domain.ValidateStages(def))
	assert.Equal(t, "Ganada", def[4].Name)

	var ve *domain.ValidationError
	require.ErrorAs(t, domain.ValidateStages(def[:1]), &ve)
	assert.Equal(t, "count", ve.Fields[0].Code)

	swapped := append([]domain.StageDraft{}, def...)
	swapped[4], swapped[5] = swapped[5], swapped[4]
	require.ErrorAs(t, domain.ValidateStages(swapped), &ve)

	bad := append([]domain.StageDraft{}, def...)
	id := uuid.New()
	bad[0] = domain.StageDraft{ID: &id, Name: "", Kind: domain.KindOpen, Probability: 101}
	bad[1].ID = &id
	require.ErrorAs(t, domain.ValidateStages(bad), &ve)
	assert.Len(t, ve.Fields, 3)

	fixed := domain.NormalizeStages([]domain.StageDraft{{Name: " a ", Kind: domain.KindWon, Probability: 3}})
	assert.Equal(t, 100, fixed[0].Probability)
	assert.Equal(t, "a", fixed[0].Name)
}

func TestDealFields(t *testing.T) {
	f := domain.DealFields{Title: "  Plan anual ", AmountCents: 120000}.Normalize()
	require.NoError(t, f.Validate())
	assert.Equal(t, "Plan anual", f.Title)
	var ve *domain.ValidationError
	require.ErrorAs(t, domain.DealFields{AmountCents: -1}.Validate(), &ve)
	assert.Len(t, ve.Fields, 2)
	require.NoError(t, domain.ValidatePipeline("Ventas", "ARS"))
	require.Error(t, domain.ValidatePipeline("", "ars"))
}

func TestLostReasonAndEvents(t *testing.T) {
	_, err := domain.LostReason(domain.KindLost, ptr("  "))
	var ve *domain.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Equal(t, "lost_reason_required", ve.Fields[0].Code)
	r, err := domain.LostReason(domain.KindLost, ptr(" Precio "))
	require.NoError(t, err)
	assert.Equal(t, "Precio", *r)
	r, err = domain.LostReason(domain.KindOpen, ptr("x"))
	require.NoError(t, err)
	assert.Nil(t, r)

	assert.Equal(t, "won", domain.EventKind(domain.KindOpen, domain.KindWon, false))
	assert.Equal(t, "lost", domain.EventKind(domain.KindWon, domain.KindLost, false))
	assert.Equal(t, "reopened", domain.EventKind(domain.KindLost, domain.KindOpen, false))
	assert.Equal(t, "moved", domain.EventKind(domain.KindOpen, domain.KindOpen, false))
	assert.Equal(t, "", domain.EventKind(domain.KindOpen, domain.KindOpen, true))
}

func TestBetween(t *testing.T) {
	p, re := domain.Between(nil, nil)
	assert.Equal(t, domain.Gap, p)
	assert.False(t, re)
	p, _ = domain.Between(ptr(1024.0), nil)
	assert.Equal(t, 2048.0, p)
	p, _ = domain.Between(nil, ptr(1024.0))
	assert.Equal(t, 0.0, p)
	p, _ = domain.Between(ptr(1024.0), ptr(2048.0))
	assert.Equal(t, 1536.0, p)
	_, re = domain.Between(ptr(1.0), ptr(1.0+1e-7))
	assert.True(t, re)
	assert.Equal(t, int64(150), domain.Weighted(300, 50))
}
