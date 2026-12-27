package app

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/deals/domain"
	"github.com/Olmedo1996/omni/internal/platform/audit"
	"github.com/Olmedo1996/omni/internal/platform/clock"
)

// Service holds the use cases of spec 0060.
type Service struct{ d Deps }

// NewService wires the service; a nil clock is the real one.
func NewService(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Service{d: d}
}

func (s *Service) now() time.Time { return s.d.Clock.Now().UTC() }

func (s *Service) changed(ctx context.Context) error {
	if s.d.Publisher == nil {
		return nil
	}
	return s.d.Publisher.DealsChanged(ctx)
}

// Pipelines lists the company's pipelines with their stages. The first visit creates the
// default one (spec 0060 §4): two visits at once create one.
func (s *Service) Pipelines(ctx context.Context, withArchived bool) ([]domain.Pipeline, error) {
	if _, err := s.d.Auth.Read(ctx); err != nil {
		return nil, err
	}
	var out []domain.Pipeline
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		n, err := s.d.Repo.CountPipelines(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			if err := s.createDefault(ctx); err != nil {
				return err
			}
		}
		out, err = s.d.Repo.Pipelines(ctx, withArchived)
		return err
	})
	return out, err
}

func (s *Service) createDefault(ctx context.Context) error {
	es := s.d.Locale == nil || s.d.Locale(ctx) != "en"
	currency := domain.DefaultCurrency
	if s.d.Currency != nil {
		if c := s.d.Currency(ctx); domain.ValidatePipeline("x", c) == nil {
			currency = c
		}
	}
	now := s.now()
	p, created, err := s.d.Repo.InsertDefaultPipeline(ctx, domain.Pipeline{ID: s.d.IDs.New(),
		Name: domain.DefaultPipelineName(es), Currency: currency, IsDefault: true}, now)
	if err != nil || !created {
		return err
	}
	for i, st := range domain.NormalizeStages(domain.DefaultStages(es)) {
		if err := s.d.Repo.InsertStage(ctx, domain.Stage{ID: s.d.IDs.New(), PipelineID: p.ID, Name: st.Name,
			Kind: st.Kind, Probability: st.Probability, Position: i}, now); err != nil {
			return err
		}
	}
	return nil
}

// Pipeline is one pipeline with its stages.
func (s *Service) Pipeline(ctx context.Context, id uuid.UUID) (domain.Pipeline, error) {
	if _, err := s.d.Auth.Read(ctx); err != nil {
		return domain.Pipeline{}, err
	}
	var out domain.Pipeline
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) (err error) {
		out, err = s.d.Repo.Pipeline(ctx, id, false)
		return err
	})
	return out, err
}

// PipelineInput is a new pipeline: its name, currency and stages.
type PipelineInput struct {
	Name     string
	Currency string
	Stages   []domain.StageDraft
}

// CreatePipeline creates a pipeline with its stages (deals.manage).
func (s *Service) CreatePipeline(ctx context.Context, in PipelineInput) (domain.Pipeline, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return domain.Pipeline{}, err
	}
	stages := domain.NormalizeStages(in.Stages)
	if len(stages) == 0 {
		stages = domain.NormalizeStages(domain.DefaultStages(s.d.Locale == nil || s.d.Locale(ctx) != "en"))
	}
	if err := joinValidation(domain.ValidatePipeline(in.Name, in.Currency), domain.ValidateStages(stages)); err != nil {
		return domain.Pipeline{}, err
	}
	var out domain.Pipeline
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		n, err := s.d.Repo.CountPipelines(ctx)
		if err != nil {
			return err
		}
		now := s.now()
		p, err := s.d.Repo.InsertPipeline(ctx, domain.Pipeline{ID: s.d.IDs.New(), Name: trim(in.Name), Currency: in.Currency,
			Position: int(n)}, now)
		if err != nil {
			return err
		}
		for i, st := range stages {
			if err := s.d.Repo.InsertStage(ctx, domain.Stage{ID: s.d.IDs.New(), PipelineID: p.ID, Name: st.Name,
				Kind: st.Kind, Probability: st.Probability, Position: i}, now); err != nil {
				return err
			}
		}
		if out, err = s.d.Repo.Pipeline(ctx, p.ID, false); err != nil {
			return err
		}
		if err := audit.Record(ctx, audit.Event{Action: "pipeline.created", TargetType: audit.TargetPipeline, TargetID: out.ID, TargetLabel: out.Name}); err != nil {
			return err
		}
		return s.changed(ctx)
	})
	return out, err
}

// PipelinePatch changes a pipeline: its name, currency, or archives it.
type PipelinePatch struct {
	Name     string
	Currency string
	Archived bool
	Version  int
}

// UpdatePipeline renames a pipeline, changes its currency or archives it (deals.manage).
func (s *Service) UpdatePipeline(ctx context.Context, id uuid.UUID, in PipelinePatch) (domain.Pipeline, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return domain.Pipeline{}, err
	}
	if err := domain.ValidatePipeline(in.Name, in.Currency); err != nil {
		return domain.Pipeline{}, err
	}
	var out domain.Pipeline
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.Pipeline(ctx, id, true)
		if err != nil {
			return err
		}
		now := s.now()
		var archivedAt *time.Time
		if in.Archived {
			archivedAt = &now
		}
		next := cur
		next.Name, next.Currency = trim(in.Name), in.Currency
		if out, err = s.d.Repo.UpdatePipeline(ctx, next, archivedAt, in.Version, now); err != nil {
			return err
		}
		action := "pipeline.updated"
		if in.Archived && !cur.Archived {
			action = "pipeline.archived"
		}
		ch := audit.DiffValues(map[string]any{"name": cur.Name, "currency": cur.Currency, "archived": cur.Archived},
			map[string]any{"name": out.Name, "currency": out.Currency, "archived": out.Archived}, nil)
		if err := audit.Record(ctx, audit.Event{Action: action, TargetType: audit.TargetPipeline, TargetID: out.ID, TargetLabel: out.Name, Changes: ch}); err != nil {
			return err
		}
		return s.changed(ctx)
	})
	return out, err
}

// SetStages replaces the stages of a pipeline (deals.manage): the list is the whole set, in
// order. A stage left out is archived, which a stage still holding deals refuses.
func (s *Service) SetStages(ctx context.Context, id uuid.UUID, version int, list []domain.StageDraft) (domain.Pipeline, error) {
	if _, err := s.d.Auth.Manage(ctx); err != nil {
		return domain.Pipeline{}, err
	}
	list = domain.NormalizeStages(list)
	if err := domain.ValidateStages(list); err != nil {
		return domain.Pipeline{}, err
	}
	var out domain.Pipeline
	err := s.d.Tx.WithTenant(ctx, func(ctx context.Context) error {
		cur, err := s.d.Repo.Pipeline(ctx, id, true)
		if err != nil {
			return err
		}
		if cur.Version != version {
			return domain.ErrVersionConflict
		}
		keep := map[uuid.UUID]bool{}
		for i, st := range list {
			if st.ID == nil {
				continue
			}
			if _, ok := stageOf(cur, *st.ID); !ok {
				return invalid("stages."+strconv.Itoa(i)+".id", "stage_not_in_pipeline")
			}
			keep[*st.ID] = true
		}
		now := s.now()
		for _, old := range cur.Stages {
			if keep[old.ID] {
				continue
			}
			n, err := s.d.Repo.DealsInStage(ctx, old.ID)
			if err != nil {
				return err
			}
			if n > 0 {
				return domain.ErrStageNotEmpty
			}
			if err := s.d.Repo.ArchiveStage(ctx, old.ID, now); err != nil {
				return err
			}
		}
		// Positions are unique per pipeline only in order, not by constraint: the new order
		// is written in one pass.
		for i, st := range list {
			stage := domain.Stage{PipelineID: id, Name: st.Name, Kind: st.Kind, Probability: st.Probability, Position: i}
			if st.ID == nil {
				stage.ID = s.d.IDs.New()
				if err := s.d.Repo.InsertStage(ctx, stage, now); err != nil {
					return err
				}
				continue
			}
			stage.ID = *st.ID
			ok, err := s.d.Repo.UpdateStage(ctx, stage, now)
			if err != nil {
				return err
			}
			if !ok {
				return invalid("stages."+strconv.Itoa(i)+".id", "stage_not_in_pipeline")
			}
			if old, found := stageOf(cur, stage.ID); found && old.Kind != stage.Kind {
				// A stage that holds deals keeps its kind: their state is the kind.
				n, err := s.d.Repo.DealsInStage(ctx, stage.ID)
				if err != nil {
					return err
				}
				if n > 0 {
					return domain.ErrStageNotEmpty
				}
			}
		}
		if _, err := s.d.Repo.TouchPipeline(ctx, id, version, now); err != nil {
			return err
		}
		if out, err = s.d.Repo.Pipeline(ctx, id, false); err != nil {
			return err
		}
		if err := audit.Record(ctx, audit.Event{Action: "pipeline.updated", TargetType: audit.TargetPipeline, TargetID: id, TargetLabel: out.Name,
			Changes: []audit.Change{{Field: "stages", Old: stageNames(cur), New: stageNames(out)}}}); err != nil {
			return err
		}
		return s.changed(ctx)
	})
	return out, err
}

func stageOf(p domain.Pipeline, id uuid.UUID) (domain.Stage, bool) {
	for _, st := range p.Stages {
		if st.ID == id {
			return st, true
		}
	}
	return domain.Stage{}, false
}

func stageNames(p domain.Pipeline) []string {
	out := make([]string, 0, len(p.Stages))
	for _, st := range p.Stages {
		out = append(out, st.Name)
	}
	return out
}

func joinValidation(errs ...error) error {
	out := &domain.ValidationError{}
	for _, err := range errs {
		if err == nil {
			continue
		}
		var ve *domain.ValidationError
		if !errors.As(err, &ve) {
			return err
		}
		out.Fields = append(out.Fields, ve.Fields...)
	}
	if len(out.Fields) == 0 {
		return nil
	}
	return out
}
