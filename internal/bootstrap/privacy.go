package bootstrap

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/ai"
	"github.com/Olmedo1996/omni/internal/modules/channels"
	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/privacy"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// useRedactor gives every module that stores what people write the rules that hide sensitive
// data (spec 0066): the receipts of the channels, the messages, the AI's inputs and readings,
// and the contacts' memories. *privacy.Module satisfies each module's Redactor port.
func useRedactor(p *privacy.Module, ch *channels.Module, conv *conversations.Module, aim *ai.Module, con *contacts.Module) {
	ch.UseRedactor(p)
	conv.UseRedactor(p)
	aim.UseRedactor(p)
	con.UseRedactor(p)
}

// useReview connects the history review of spec 0066 §4.6 to what it reads, stage by stage:
// the messages of conversations, the receipts of channels and the readings of ai.
func useReview(p *privacy.Module, ch *channels.Module, conv *conversations.Module, aim *ai.Module, j *jobs.Client) {
	var ins privacy.Inserter
	if j != nil {
		ins = j
	}
	p.UseReview(reviewSources{channels: ch, conversations: conv, ai: aim}, ins)
}

type reviewSources struct {
	channels      *channels.Module
	conversations *conversations.Module
	ai            *ai.Module
}

func (s reviewSources) ReviewStage(ctx context.Context, tenant uuid.UUID, stage string, after *uuid.UUID, limit int, redact privacy.RedactFunc) (privacy.ReviewPage, error) {
	switch stage {
	case privacy.StageMessages:
		p, err := s.conversations.ReviewMessages(ctx, after, limit, conversations.RedactFunc(redact))
		return privacy.ReviewPage{Last: p.Last, Scanned: p.Scanned, Changed: p.Changed}, err
	case privacy.StageReceipts:
		p, err := s.channels.ReviewReceipts(ctx, after, limit, channels.RedactFunc(redact))
		return privacy.ReviewPage{Last: p.Last, Scanned: p.Scanned, Changed: p.Changed}, err
	case privacy.StageReadings:
		p, err := s.ai.ReviewReadings(ctx, tenant, after, limit, ai.RedactFunc(redact))
		return privacy.ReviewPage{Last: p.Last, Scanned: p.Scanned, Changed: p.Changed}, err
	}
	return privacy.ReviewPage{}, fmt.Errorf("bootstrap: unknown review stage %q", stage)
}
