package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// DefaultListButton is the button of a WhatsApp list when the message names none.
const DefaultListButton = "Ver opciones"

// OptionsDelivery is what a channel with buttons needs to send a message with options
// (spec 0062): each option with the data the provider sends back when it is picked.
type OptionsDelivery struct {
	Items []OptionDelivery
	// ListButton opens the list on WhatsApp; List says WhatsApp shows a list, not buttons.
	ListButton string
	List       bool
}

// OptionDelivery is one option as the provider gets it.
type OptionDelivery struct {
	Payload, Title, Description string
}

var messageOptions, _ = meter.Int64Counter("omni.messages.options",
	metric.WithDescription("Messages with options (spec 0062) by result (sent|chosen_button|chosen_typed)."))

func observeOptions(ctx context.Context, result string) {
	messageOptions.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}

// optionsDelivery is the options of m as the channel sends them; nil when m has none.
// A channel without buttons gets the text with the numbered options instead (body).
func (s *Service) optionsDelivery(ctx context.Context, m domain.Message, caps ChannelCaps) (*OptionsDelivery, string, error) {
	byID, err := s.d.Messages.OptionsFor(ctx, []uuid.UUID{m.ID})
	if err != nil {
		return nil, m.Body, err
	}
	o, ok := byID[m.ID]
	if !ok {
		return nil, m.Body, nil
	}
	if !caps.Options {
		return nil, o.Numbered(m.Body), nil
	}
	d := &OptionsDelivery{ListButton: o.ListButton, List: o.UseList(), Items: make([]OptionDelivery, len(o.Items))}
	if d.ListButton == "" {
		d.ListButton = DefaultListButton
	}
	for i, it := range o.Items {
		d.Items[i] = OptionDelivery{Payload: domain.OptionPayload(m.ID, it.Key), Title: it.Title, Description: it.Description}
	}
	return d, m.Body, nil
}

// withOptions fills the options of the messages that have some.
func (s *Service) withOptions(ctx context.Context, list []domain.Message) error {
	var ids []uuid.UUID
	for _, m := range list {
		if m.Direction == domain.DirectionOutgoing && m.Kind == domain.KindMessage {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	byID, err := s.d.Messages.OptionsFor(ctx, ids)
	if err != nil {
		return err
	}
	for i := range list {
		if o, ok := byID[list[i].ID]; ok {
			list[i].Options = &o
		}
	}
	return nil
}

// chosenOption finds what a message of the contact answers (spec 0062 §4): the option of
// the payload of a button when it names a message with options of the conversation, or
// else a typed number or title for the last message sent, within TypedAnswerWindow.
// It returns the message with the options too; nil when the message answers none.
func (s *Service) chosenOption(ctx context.Context, conversation uuid.UUID, in IncomingMessage, now time.Time) (*domain.ChosenOption, *uuid.UUID, bool, error) {
	if in.Comment != nil || in.Email != nil && (in.Email.AutoReply || in.Email.Bounce) {
		return nil, nil, false, nil
	}
	if in.OptionPayload != "" {
		id, key, ok := domain.ParseOptionPayload(in.OptionPayload)
		if !ok {
			return nil, nil, false, nil
		}
		o, err := s.optionsOf(ctx, conversation, id)
		if err != nil || o == nil {
			return nil, nil, false, err
		}
		it, ok := o.Get(key)
		if !ok {
			return nil, nil, false, nil
		}
		return &domain.ChosenOption{Key: it.Key, Title: it.Title}, &id, true, nil
	}
	if in.ContentType != domain.ContentText || in.Body == "" {
		return nil, nil, false, nil
	}
	id, at, err := s.d.Messages.LastOutgoing(ctx, conversation)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return nil, nil, false, nil
	case err != nil:
		return nil, nil, false, err
	case now.Sub(at) > domain.TypedAnswerWindow:
		return nil, nil, false, nil
	}
	byID, err := s.d.Messages.OptionsFor(ctx, []uuid.UUID{id})
	if err != nil {
		return nil, nil, false, err
	}
	o, ok := byID[id]
	if !ok {
		return nil, nil, false, nil
	}
	it, ok := o.Match(in.Body)
	if !ok {
		return nil, nil, false, nil
	}
	return &domain.ChosenOption{Key: it.Key, Title: it.Title}, &id, false, nil
}

// optionsOf returns the options of message when it is an outgoing message of the
// conversation; nil otherwise (another conversation, another company's id, no options).
func (s *Service) optionsOf(ctx context.Context, conversation, message uuid.UUID) (*domain.Options, error) {
	m, err := s.d.Messages.Get(ctx, message)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, err
	case m.ConversationID != conversation || m.Direction != domain.DirectionOutgoing || m.Kind != domain.KindMessage:
		return nil, nil
	}
	byID, err := s.d.Messages.OptionsFor(ctx, []uuid.UUID{message})
	if err != nil {
		return nil, err
	}
	o, ok := byID[message]
	if !ok {
		return nil, nil
	}
	return &o, nil
}

// recordChosen marks the option the contact chose on the message with the options, in
// the transaction of ctx, and announces the change.
func (s *Service) recordChosen(ctx context.Context, options uuid.UUID, c domain.ChosenOption, now time.Time, tapped bool) error {
	if err := s.d.Messages.SetOptionsChosen(ctx, options, c.Key, now); err != nil {
		return err
	}
	observeOptions(ctx, map[bool]string{true: "chosen_button", false: "chosen_typed"}[tapped])
	return s.announceStored(ctx, options)
}

// validateOptions checks what may go with options: a message with text alone.
func (in SendInput) validateOptions() error {
	if in.Options == nil {
		return nil
	}
	switch {
	case in.Kind != domain.KindMessage || in.Template != nil || in.Email != nil:
		return domain.ErrOptionsNotAllowed
	case len(in.AttachmentIDs) > 0 || in.ReplyTo != nil:
		return domain.ErrOptionsWithFiles
	}
	if _, err := domain.NewOptions(*in.Options); err != nil {
		return err
	}
	return domain.ValidateOptionsBody(in.Body)
}
