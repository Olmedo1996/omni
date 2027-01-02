package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/deals/domain"
	"github.com/Olmedo1996/omni/internal/platform/audit"
)

// BoardCards is how many cards of each column the board brings at first.
const BoardCards = 50

// Column is a stage of the board with its totals and its first cards.
type Column struct {
	Stage    domain.Stage
	Count    int64
	Amount   int64
	Weighted int64
	Deals    []domain.Deal
	// More says the column has more cards than it brought.
	More bool
}

// Board is a pipeline with its columns.
type Board struct {
	Pipeline domain.Pipeline
	Columns  []Column
}

// BoardQuery narrows the board: only the asker's deals, and a text in the title or the name
// of the contact.
type BoardQuery struct {
	Mine bool
	Q    string
}

// closedSince is when the closing columns start counting: the first day of this month.
func (s *Service) closedSince() time.Time {
	n := s.now()
	return time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func (s *Service) filter(a Actor, q BoardQuery) Filter {
	f := Filter{Q: strings.TrimSpace(q.Q), ClosedSince: s.closedSince()}
	if len(f.Q) > 100 {
		f.Q = f.Q[:100]
	}
	if q.Mine {
		u := a.UserID
		f.OwnerID = &u
	}
	return f
}

// Board is the Kanban board of a pipeline (spec 0060 §7).
func (s *Service) Board(ctx context.Context, pipeline uuid.UUID, q BoardQuery) (Board, error) {
	a, err := s.d.Auth.Read(ctx)
	if err != nil {
		return Board{}, err
	}
	f := s.filter(a, q)
	var out Board
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		p, err := s.d.Repo.Pipeline(ctx, pipeline, false)
		if err != nil {
			return err
		}
		totals, err := s.d.Repo.Totals(ctx, pipeline, f)
		if err != nil {
			return err
		}
		byStage := map[uuid.UUID]StageTotal{}
		for _, t := range totals {
			byStage[t.StageID] = t
		}
		out.Pipeline = p
		for _, st := range p.Stages {
			t := byStage[st.ID]
			cards, err := s.d.Repo.StageDeals(ctx, st.ID, f, Cursor{Position: -1e300}, BoardCards+1)
			if err != nil {
				return err
			}
			col := Column{Stage: st, Count: t.Count, Amount: t.Amount, Weighted: domain.Weighted(t.Amount, st.Probability)}
			if len(cards) > BoardCards {
				cards, col.More = cards[:BoardCards], true
			}
			col.Deals = cards
			out.Columns = append(out.Columns, col)
		}
		return nil
	})
	return out, err
}

// StageDeals is the next page of a column.
func (s *Service) StageDeals(ctx context.Context, stage uuid.UUID, q BoardQuery, after *Cursor, limit int) ([]domain.Deal, *Cursor, error) {
	a, err := s.d.Auth.Read(ctx)
	if err != nil {
		return nil, nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = BoardCards
	}
	from := Cursor{Position: -1e300}
	if after != nil {
		from = *after
	}
	f := s.filter(a, q)
	var out []domain.Deal
	var next *Cursor
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.d.Repo.Stage(ctx, stage, false); err != nil {
			return err
		}
		list, err := s.d.Repo.StageDeals(ctx, stage, f, from, limit+1)
		if err != nil {
			return err
		}
		if len(list) > limit {
			list = list[:limit]
			last := list[len(list)-1]
			next = &Cursor{Position: last.Position, ID: last.ID}
		}
		out = list
		return nil
	})
	return out, next, err
}

// DealInput is a new deal.
type DealInput struct {
	domain.DealFields
	PipelineID     *uuid.UUID
	StageID        *uuid.UUID
	ContactID      *uuid.UUID
	ConversationID *uuid.UUID
	// OwnerSet says OwnerID was sent: without it the creator owns the deal.
	OwnerSet bool
}

func invalid(field, code string) error {
	return &domain.ValidationError{Fields: []domain.FieldError{{Field: field, Code: code}}}
}

// CreateDeal creates a deal in the first stage of its pipeline, or the one asked for (deals.write).
func (s *Service) CreateDeal(ctx context.Context, in DealInput) (domain.Deal, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return domain.Deal{}, err
	}
	f := in.Normalize()
	if err := f.Validate(); err != nil {
		return domain.Deal{}, err
	}
	if !in.OwnerSet {
		u := a.UserID
		f.OwnerID = &u
	}
	var out domain.Deal
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		contact, err := s.contactOf(ctx, in.ContactID, in.ConversationID)
		if err != nil {
			return err
		}
		if err := s.checkOwner(ctx, f.OwnerID); err != nil {
			return err
		}
		p, err := s.pipelineFor(ctx, in.PipelineID)
		if err != nil {
			return err
		}
		if p.Archived {
			return domain.ErrArchived
		}
		stage := p.Stages[0]
		if in.StageID != nil {
			st, ok := stageOf(p, *in.StageID)
			if !ok {
				return invalid("stage_id", "stage_not_in_pipeline")
			}
			if st.Kind == domain.KindLost {
				return invalid("stage_id", "lost_reason_required")
			}
			stage = st
		}
		if _, err := s.d.Repo.Stage(ctx, stage.ID, true); err != nil {
			return err
		}
		last, err := s.d.Repo.LastPosition(ctx, stage.ID)
		if err != nil {
			return err
		}
		now := s.now()
		d := domain.Deal{ID: s.d.IDs.New(), PipelineID: p.ID, StageID: stage.ID, Title: f.Title, ContactID: contact,
			ConversationID: in.ConversationID, OwnerID: f.OwnerID, AmountCents: f.AmountCents, ExpectedCloseOn: f.ExpectedCloseOn,
			Notes: f.Notes, Status: stage.Kind, Position: last + domain.Gap, CreatedBy: &a.UserID}
		if stage.Kind != domain.KindOpen {
			d.ClosedAt = &now
		}
		if err := s.d.Repo.InsertDeal(ctx, d, now); err != nil {
			return err
		}
		to := stage.ID
		if err := s.d.Repo.InsertEvent(ctx, NewEvent{ID: s.d.IDs.New(), DealID: d.ID, Kind: "created", ToStage: &to, ActorID: &a.UserID, At: now}); err != nil {
			return err
		}
		if out, err = s.d.Repo.Deal(ctx, d.ID); err != nil {
			return err
		}
		if err := audit.Record(ctx, audit.Event{Action: "deal.created", TargetType: audit.TargetDeal, TargetID: out.ID, TargetLabel: out.Title}); err != nil {
			return err
		}
		if err := s.publish(ctx, WebhookDealCreated, out, nil); err != nil {
			return err
		}
		return s.changed(ctx)
	})
	if err == nil {
		dealMoves.Add(ctx, 1, kindAttr("created"))
	}
	return out, err
}

// contactOf is the contact of a new deal: the one given, or the conversation's. When both are
// given they must match.
func (s *Service) contactOf(ctx context.Context, contact, conversation *uuid.UUID) (uuid.UUID, error) {
	if conversation != nil {
		c, err := s.d.Repo.ConversationContact(ctx, *conversation)
		if errors.Is(err, domain.ErrNotFound) {
			return uuid.Nil, invalid("conversation_id", "not_found")
		}
		if err != nil {
			return uuid.Nil, err
		}
		if contact != nil && *contact != c {
			return uuid.Nil, invalid("contact_id", "not_of_conversation")
		}
		return c, nil
	}
	if contact == nil {
		return uuid.Nil, invalid("contact_id", "required")
	}
	ok, err := s.d.Repo.ContactExists(ctx, *contact)
	if err != nil {
		return uuid.Nil, err
	}
	if !ok {
		return uuid.Nil, invalid("contact_id", "not_found")
	}
	return *contact, nil
}

func (s *Service) checkOwner(ctx context.Context, owner *uuid.UUID) error {
	if owner == nil {
		return nil
	}
	ok, err := s.d.Repo.IsMember(ctx, *owner)
	if err != nil {
		return err
	}
	if !ok {
		return invalid("owner_id", "not_member")
	}
	return nil
}

// pipelineFor is the pipeline asked for, or the default one (created on the first visit).
func (s *Service) pipelineFor(ctx context.Context, id *uuid.UUID) (domain.Pipeline, error) {
	if id != nil {
		p, err := s.d.Repo.Pipeline(ctx, *id, false)
		if errors.Is(err, domain.ErrNotFound) {
			return p, invalid("pipeline_id", "not_found")
		}
		return p, err
	}
	n, err := s.d.Repo.CountPipelines(ctx)
	if err != nil {
		return domain.Pipeline{}, err
	}
	if n == 0 {
		if err := s.createDefault(ctx); err != nil {
			return domain.Pipeline{}, err
		}
	}
	list, err := s.d.Repo.Pipelines(ctx, false)
	if err != nil {
		return domain.Pipeline{}, err
	}
	if len(list) == 0 {
		return domain.Pipeline{}, invalid("pipeline_id", "required")
	}
	return list[0], nil
}

// Deal is one deal.
func (s *Service) Deal(ctx context.Context, id uuid.UUID) (domain.Deal, error) {
	if _, err := s.d.Auth.Read(ctx); err != nil {
		return domain.Deal{}, err
	}
	var out domain.Deal
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) (err error) {
		out, err = s.d.Repo.Deal(ctx, id)
		return err
	})
	return out, err
}

// UpdateDeal changes what a person writes of a deal (deals.write).
func (s *Service) UpdateDeal(ctx context.Context, id uuid.UUID, f domain.DealFields, version int) (domain.Deal, error) {
	if _, err := s.d.Auth.Write(ctx); err != nil {
		return domain.Deal{}, err
	}
	f = f.Normalize()
	if err := f.Validate(); err != nil {
		return domain.Deal{}, err
	}
	var out domain.Deal
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.d.Repo.Deal(ctx, id); err != nil {
			return err
		}
		if err := s.checkOwner(ctx, f.OwnerID); err != nil {
			return err
		}
		ok, err := s.d.Repo.UpdateDeal(ctx, id, f, version, s.now())
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrVersionConflict
		}
		if out, err = s.d.Repo.Deal(ctx, id); err != nil {
			return err
		}
		if err := s.publish(ctx, WebhookDealUpdated, out, nil); err != nil {
			return err
		}
		return s.changed(ctx)
	})
	return out, err
}

// MoveInput is where a person drops a card: the stage and its neighbours there.
type MoveInput struct {
	StageID    uuid.UUID
	BeforeID   *uuid.UUID // the card that ends up above it
	AfterID    *uuid.UUID // the card that ends up below it
	LostReason *string
	Version    int
}

// MoveDeal moves a deal to a stage of its pipeline and a place in that column; to a closing
// stage it is won or lost, back to an open one it is reopened (deals.write).
func (s *Service) MoveDeal(ctx context.Context, id uuid.UUID, in MoveInput) (domain.Deal, error) {
	a, err := s.d.Auth.Write(ctx)
	if err != nil {
		return domain.Deal{}, err
	}
	var out domain.Deal
	var kind string
	err = s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.LockDeal(ctx, id)
		if err != nil {
			return err
		}
		if cur.Version != in.Version {
			return domain.ErrVersionConflict
		}
		from, err := s.d.Repo.Stage(ctx, cur.StageID, false)
		if err != nil {
			return err
		}
		// The column takes turns: the order of its cards is computed under this lock.
		to, err := s.d.Repo.Stage(ctx, in.StageID, true)
		if errors.Is(err, domain.ErrNotFound) || (err == nil && to.PipelineID != cur.PipelineID) {
			return invalid("stage_id", "stage_not_in_pipeline")
		}
		if err != nil {
			return err
		}
		reason, err := domain.LostReason(to.Kind, in.LostReason)
		if err != nil {
			return err
		}
		pos, err := s.place(ctx, to.ID, id, in.BeforeID, in.AfterID)
		if err != nil {
			return err
		}
		now := s.now()
		m := Move{StageID: to.ID, Status: to.Kind, Position: pos, LostReason: reason}
		if to.Kind != domain.KindOpen {
			m.ClosedAt = cur.ClosedAt
			if from.Kind != to.Kind || m.ClosedAt == nil {
				m.ClosedAt = &now
			}
		}
		ok, err := s.d.Repo.MoveDeal(ctx, id, m, in.Version, now)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrVersionConflict
		}
		kind = domain.EventKind(from.Kind, to.Kind, from.ID == to.ID)
		event := s.d.IDs.New()
		if kind != "" {
			fs, ts := from.ID, to.ID
			if err := s.d.Repo.InsertEvent(ctx, NewEvent{ID: event, DealID: id, Kind: kind, FromStage: &fs, ToStage: &ts, ActorID: &a.UserID, At: now}); err != nil {
				return err
			}
		}
		if out, err = s.d.Repo.Deal(ctx, id); err != nil {
			return err
		}
		if kind != "" {
			fs := from.ID
			if err := s.publish(ctx, webhookOf(kind), out, &fs); err != nil {
				return err
			}
			if err := s.automate(ctx, event, out, from.ID); err != nil {
				return err
			}
		}
		if kind == "won" || kind == "lost" {
			if err := audit.Record(ctx, audit.Event{Action: "deal." + kind, TargetType: audit.TargetDeal, TargetID: id, TargetLabel: out.Title}); err != nil {
				return err
			}
		}
		return s.changed(ctx)
	})
	if err == nil && kind != "" {
		dealMoves.Add(ctx, 1, kindAttr(kind))
	}
	return out, err
}

// place is the position of a card dropped in a stage between two neighbours. A neighbour
// that is not in the column is refused (the board was stale: it reloads); a gap too small
// renumbers the column once.
func (s *Service) place(ctx context.Context, stage, moving uuid.UUID, beforeID, afterID *uuid.UUID) (float64, error) {
	// The card itself is no neighbour, and one card on both sides is one neighbour above.
	if beforeID != nil && *beforeID == moving {
		beforeID = nil
	}
	if afterID != nil && (*afterID == moving || (beforeID != nil && *afterID == *beforeID)) {
		afterID = nil
	}
	for try := 0; try < 2; try++ {
		before, err := s.neighbour(ctx, stage, beforeID, "before_id")
		if err != nil {
			return 0, err
		}
		after, err := s.neighbour(ctx, stage, afterID, "after_id")
		if err != nil {
			return 0, err
		}
		switch {
		case before == nil && after == nil:
			last, err := s.d.Repo.LastPosition(ctx, stage)
			if err != nil {
				return 0, err
			}
			if last > 0 {
				before = &last
			}
		case before != nil && after == nil:
			// The card below the one above: dropping after a card keeps it before the next.
			if after, err = s.d.Repo.Next(ctx, stage, *before, moving); err != nil {
				return 0, err
			}
		case before == nil && after != nil:
			if before, err = s.d.Repo.Previous(ctx, stage, *after, moving); err != nil {
				return 0, err
			}
		}
		if before != nil && after != nil && *before > *after {
			before, after = after, before
		}
		pos, renumber := domain.Between(before, after)
		if !renumber {
			return pos, nil
		}
		if err := s.d.Repo.Renumber(ctx, stage); err != nil {
			return 0, err
		}
	}
	return 0, errors.New("deals: no room in the column after renumbering")
}

func (s *Service) neighbour(ctx context.Context, stage uuid.UUID, id *uuid.UUID, field string) (*float64, error) {
	if id == nil {
		return nil, nil
	}
	p, err := s.d.Repo.Position(ctx, stage, *id)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, invalid(field, "not_in_stage")
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// DeleteDeal deletes a deal and its history (deals.write).
func (s *Service) DeleteDeal(ctx context.Context, id uuid.UUID, version int) error {
	if _, err := s.d.Auth.Write(ctx); err != nil {
		return err
	}
	return s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.Deal(ctx, id)
		if err != nil {
			return err
		}
		ok, err := s.d.Repo.DeleteDeal(ctx, id, version)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrVersionConflict
		}
		if err := audit.Record(ctx, audit.Event{Action: "deal.deleted", TargetType: audit.TargetDeal, TargetID: id, TargetLabel: cur.Title}); err != nil {
			return err
		}
		if err := s.publish(ctx, WebhookDealDeleted, cur, nil); err != nil {
			return err
		}
		return s.changed(ctx)
	})
}

// Events is the history of a deal.
func (s *Service) Events(ctx context.Context, id uuid.UUID) ([]Event, error) {
	if _, err := s.d.Auth.Read(ctx); err != nil {
		return nil, err
	}
	var out []Event
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		if _, err := s.d.Repo.Deal(ctx, id); err != nil {
			return err
		}
		var err error
		out, err = s.d.Repo.Events(ctx, id)
		return err
	})
	return out, err
}

// ContactDeals are the deals of a contact and of the contacts merged into it.
func (s *Service) ContactDeals(ctx context.Context, contact uuid.UUID) ([]domain.Deal, error) {
	if _, err := s.d.Auth.Read(ctx); err != nil {
		return nil, err
	}
	var out []domain.Deal
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) (err error) {
		out, err = s.d.Repo.ContactDeals(ctx, contact)
		return err
	})
	return out, err
}

// ConversationDeals are the deals that came from a conversation.
func (s *Service) ConversationDeals(ctx context.Context, conversation uuid.UUID) ([]domain.Deal, error) {
	if _, err := s.d.Auth.Read(ctx); err != nil {
		return nil, err
	}
	var out []domain.Deal
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) (err error) {
		out, err = s.d.Repo.ConversationDeals(ctx, conversation)
		return err
	})
	return out, err
}

func trim(s string) string { return strings.TrimSpace(s) }
