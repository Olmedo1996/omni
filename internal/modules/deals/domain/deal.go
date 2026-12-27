// Package domain holds the rules of the sales pipeline (spec 0060): pipelines and their
// stages, deals that move through them and the order of the cards of a column.
package domain

import (
	"errors"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Kind is what a stage means: a step of the sale, or its end.
type Kind string

// The kinds of a stage: open steps of the sale, then exactly one won and one lost.
const (
	KindOpen Kind = "open"
	KindWon  Kind = "won"
	KindLost Kind = "lost"
)

// Status is the state of a deal: the kind of its stage.
type Status = Kind

// Limits of spec 0060 §5.
const (
	MaxPipelineName = 80
	MaxStageName    = 60
	MinStages       = 2
	MaxStages       = 20
	MaxTitle        = 200
	MaxNotes        = 5000
	MaxLostReason   = 200
	MaxAmountCents  = int64(10_000_000_000_000)
	DefaultCurrency = "USD"
)

// The failures the API tells apart.
var (
	// ErrNotFound is a pipeline, stage or deal that is not in the company.
	ErrNotFound = errors.New("deals: not found")
	// ErrVersionConflict is an edit or move of a version that changed meanwhile.
	ErrVersionConflict = errors.New("deals: version conflict")
	// ErrStageNotEmpty is a stage with open deals that cannot be archived or change kind.
	ErrStageNotEmpty = errors.New("deals: stage has open deals")
	// ErrArchived is a pipeline that is archived: its deals are read only.
	ErrArchived = errors.New("deals: pipeline archived")
)

// FieldError is a field the rules refuse, with its code.
type FieldError struct{ Field, Code string }

// ValidationError lists the fields refused.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string { return "deals: validation failed" }

func (e *ValidationError) add(field, code string) {
	e.Fields = append(e.Fields, FieldError{field, code})
}

func (e *ValidationError) err() error {
	if e == nil || len(e.Fields) == 0 {
		return nil
	}
	return e
}

// Stage is a column of a pipeline.
type Stage struct {
	ID          uuid.UUID
	PipelineID  uuid.UUID
	Name        string
	Kind        Kind
	Probability int
	Position    int
}

// Pipeline is a sales pipeline with its stages in order.
type Pipeline struct {
	ID        uuid.UUID
	Name      string
	Currency  string
	IsDefault bool
	Position  int
	Archived  bool
	Version   int
	Stages    []Stage
	CreatedAt time.Time
}

// StageDraft is a stage as a person writes it: an existing one keeps its ID.
type StageDraft struct {
	ID          *uuid.UUID
	Name        string
	Kind        Kind
	Probability int
}

// DefaultStages are the stages of the pipeline created the first time (spec 0060 §4).
func DefaultStages(es bool) []StageDraft {
	names := []string{"New", "Qualified", "Proposal", "Negotiation", "Won", "Lost"}
	if es {
		names = []string{"Nuevo", "Calificado", "Propuesta", "Negociación", "Ganada", "Perdida"}
	}
	probs := []int{10, 25, 50, 75, 100, 0}
	out := make([]StageDraft, 0, len(names))
	for i, n := range names {
		k := KindOpen
		switch i {
		case 4:
			k = KindWon
		case 5:
			k = KindLost
		}
		out = append(out, StageDraft{Name: n, Kind: k, Probability: probs[i]})
	}
	return out
}

// DefaultPipelineName is the name of the pipeline created the first time.
func DefaultPipelineName(es bool) string {
	if es {
		return "Ventas"
	}
	return "Sales"
}

var currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)

// ValidatePipeline checks the name and the currency.
func ValidatePipeline(name, currency string) error {
	ve := &ValidationError{}
	if n := utf8.RuneCountInString(strings.TrimSpace(name)); n == 0 || n > MaxPipelineName {
		ve.add("name", "invalid")
	}
	if !currencyRe.MatchString(currency) {
		ve.add("currency", "invalid")
	}
	return ve.err()
}

// NormalizeStages trims the names and fixes the probability of the closing stages.
func NormalizeStages(list []StageDraft) []StageDraft {
	out := make([]StageDraft, len(list))
	for i, s := range list {
		s.Name = strings.TrimSpace(s.Name)
		switch s.Kind {
		case KindWon:
			s.Probability = 100
		case KindLost:
			s.Probability = 0
		}
		out[i] = s
	}
	return out
}

// ValidateStages checks spec 0060 §5: 2 to 20 stages, names, probabilities, exactly one won
// and one lost stage, at the end and in that order.
func ValidateStages(list []StageDraft) error {
	ve := &ValidationError{}
	if len(list) < MinStages || len(list) > MaxStages {
		ve.add("stages", "count")
		return ve
	}
	won, lost := 0, 0
	seen := map[uuid.UUID]bool{}
	for i, s := range list {
		f := "stages." + itoa(i)
		if n := utf8.RuneCountInString(s.Name); n == 0 || n > MaxStageName {
			ve.add(f+".name", "invalid")
		}
		if s.Probability < 0 || s.Probability > 100 {
			ve.add(f+".probability", "invalid")
		}
		if s.ID != nil {
			if seen[*s.ID] {
				ve.add(f+".id", "duplicate")
			}
			seen[*s.ID] = true
		}
		switch s.Kind {
		case KindWon:
			won++
		case KindLost:
			lost++
		case KindOpen:
		default:
			ve.add(f+".kind", "invalid")
		}
	}
	n := len(list)
	if won != 1 || lost != 1 || list[n-2].Kind != KindWon || list[n-1].Kind != KindLost {
		ve.add("stages", "closing_stages")
	}
	return ve.err()
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b [20]byte
	p := len(b)
	for i > 0 {
		p--
		b[p] = byte('0' + i%10)
		i /= 10
	}
	return string(b[p:])
}

// Deal is a sale of a contact.
type Deal struct {
	ID              uuid.UUID
	PipelineID      uuid.UUID
	StageID         uuid.UUID
	Title           string
	ContactID       uuid.UUID
	ContactName     string
	ConversationID  *uuid.UUID
	OwnerID         *uuid.UUID
	OwnerName       string
	AmountCents     int64
	ExpectedCloseOn *time.Time
	Notes           string
	Status          Status
	LostReason      *string
	Position        float64
	ClosedAt        *time.Time
	Version         int
	CreatedBy       *uuid.UUID
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// DealFields are what a person writes of a deal.
type DealFields struct {
	Title           string
	AmountCents     int64
	ExpectedCloseOn *time.Time
	Notes           string
	OwnerID         *uuid.UUID
}

// Normalize trims the texts.
func (f DealFields) Normalize() DealFields {
	f.Title = strings.TrimSpace(f.Title)
	f.Notes = strings.TrimSpace(f.Notes)
	return f
}

// Validate checks spec 0060 §5.
func (f DealFields) Validate() error {
	ve := &ValidationError{}
	if n := utf8.RuneCountInString(f.Title); n == 0 || n > MaxTitle {
		ve.add("title", "invalid")
	}
	if f.AmountCents < 0 || f.AmountCents > MaxAmountCents {
		ve.add("amount_cents", "invalid")
	}
	if utf8.RuneCountInString(f.Notes) > MaxNotes {
		ve.add("notes", "too_long")
	}
	return ve.err()
}

// LostReason checks the reason a deal is lost for: required when moving to a lost stage.
func LostReason(kind Kind, reason *string) (*string, error) {
	if kind != KindLost {
		return nil, nil
	}
	if reason == nil || strings.TrimSpace(*reason) == "" {
		return nil, &ValidationError{Fields: []FieldError{{"lost_reason", "lost_reason_required"}}}
	}
	r := strings.TrimSpace(*reason)
	if utf8.RuneCountInString(r) > MaxLostReason {
		return nil, &ValidationError{Fields: []FieldError{{"lost_reason", "too_long"}}}
	}
	return &r, nil
}

// EventKind is what happened to a deal, for its history.
func EventKind(from, to Kind, sameStage bool) string {
	switch {
	case to == KindWon && from != KindWon:
		return "won"
	case to == KindLost && from != KindLost:
		return "lost"
	case from != KindOpen && to == KindOpen:
		return "reopened"
	case sameStage:
		return ""
	}
	return "moved"
}

// Gap is the distance between two cards placed one after another.
const Gap = 1024.0

// MinGap is the smallest gap kept between two cards; below it the column is renumbered.
const MinGap = 1e-6

// Between is the position of a card put between two others (nil: no card on that side).
// renumber says the gap is too small: renumber the column and ask again.
func Between(before, after *float64) (pos float64, renumber bool) {
	switch {
	case before == nil && after == nil:
		return Gap, false
	case before == nil:
		return *after - Gap, false
	case after == nil:
		return *before + Gap, false
	}
	if *after-*before < MinGap || math.IsNaN(*after-*before) {
		return 0, true
	}
	return *before + (*after-*before)/2, false
}

// Weighted is the amount weighted by the probability of the stage, in cents.
func Weighted(amountCents int64, probability int) int64 {
	return amountCents * int64(probability) / 100
}
