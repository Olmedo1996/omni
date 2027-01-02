package app

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/webchat/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// PublicConfig is what any page of an allowed site may read of a widget: never the
// domains, the secret or who is busy.
type PublicConfig struct {
	InboxName string
	Settings  domain.Settings
	Online    bool
	Agents    []Agent
	// Attachments says whether the visitor may attach files now; MaxBytes is the largest
	// and AcceptedKinds the kinds the inbox takes (spec 0029 §4).
	Attachments   bool
	MaxBytes      int64
	AcceptedKinds []string
}

// VisitorState is what the widget needs to know of its visitor.
type VisitorState struct {
	ID       uuid.UUID
	Verified bool
	HasName  bool
	HasEmail bool
	HasPhone bool
	// HasConversation: the visitor has written before, so the form before the chat is skipped.
	HasConversation bool
}

// SessionInput opens or renews a session from a page of the site.
type SessionInput struct {
	Key, Origin string
	// Token is the token the page kept from an earlier session, if any.
	Token string
	Meta  domain.Meta
}

// Session is the answer of a session: the token to keep (empty when the old one stays)
// and what to show.
type Session struct {
	Token   string
	Config  PublicConfig
	Visitor VisitorState
}

// OpenSession checks the page against the sites of the widget and returns its public
// settings with a visitor token: the one sent, renewed, or a new one. A token is bound to
// the site that opened it; another site gets a new visitor.
func (s *Service) OpenSession(ctx context.Context, in SessionInput) (Session, error) {
	var out Session
	meta := cleanMeta(in.Meta)
	err := s.open(ctx, in.Key, in.Origin, func(ctx context.Context, sc *scope) error {
		now := s.d.Clock.Now()
		expires := now.Add(domain.VisitorTTL)
		var v domain.Visitor
		found := false
		if tok, err := domain.ParseVisitorToken(in.Token); err == nil && tok.Tenant == sc.widget.TenantID {
			old, err := s.d.Repo.VisitorByToken(ctx, tok.Hash, now)
			switch {
			case err == nil && old.ConnectionID == sc.widget.ConnectionID && old.Origin == in.Origin:
				if v, err = s.d.Repo.TouchVisitor(ctx, old.ID, meta, expires, now); err != nil {
					return err
				}
				found = true
			case err != nil && !errors.Is(err, domain.ErrNotFound):
				return err
			}
		}
		if !found {
			raw, tok, err := domain.NewVisitorToken(s.d.Random, sc.widget.TenantID)
			if err != nil {
				return err
			}
			v, err = s.d.Repo.InsertVisitor(ctx, NewVisitor{
				ID: s.d.IDs.New(), ConnectionID: sc.widget.ConnectionID, TokenHash: tok.Hash, Origin: in.Origin,
				Meta: meta, ExpiresAt: expires, Now: now,
			})
			if err != nil {
				return err
			}
			out.Token = raw
		}
		sc.visitor = v
		cfg, err := s.publicConfig(ctx, sc)
		if err != nil {
			return err
		}
		st, err := s.visitorState(ctx, sc)
		if err != nil {
			return err
		}
		out.Config, out.Visitor = cfg, st
		return nil
	})
	return out, err
}

// publicConfig reads availability: online when someone of the inbox can receive
// conversations now, with the names of up to MaxAgents of them.
func (s *Service) publicConfig(ctx context.Context, sc *scope) (PublicConfig, error) {
	cfg := PublicConfig{InboxName: sc.inbox.Name, Settings: sc.settings, Agents: []Agent{}}
	if s.filesOn(sc) {
		cfg.Attachments, cfg.MaxBytes = true, s.d.Files.MaxBytes()
		cfg.AcceptedKinds = append([]string{}, sc.inbox.FileKinds...)
	}
	members, err := s.d.Inboxes.Members(ctx, sc.inbox.ID)
	if err != nil {
		return cfg, err
	}
	receiving, err := s.d.Agents.Receiving(ctx, members)
	if err != nil {
		return cfg, err
	}
	if len(receiving) == 0 {
		return cfg, nil
	}
	cfg.Online = true
	slices.SortFunc(receiving, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	if len(receiving) > MaxAgents {
		receiving = receiving[:MaxAgents]
	}
	names, err := s.d.Agents.Names(ctx, receiving)
	if err != nil {
		return cfg, err
	}
	for _, id := range receiving {
		if n := names[id]; n != "" {
			cfg.Agents = append(cfg.Agents, Agent{ID: id, Name: n})
		}
	}
	return cfg, nil
}

func (s *Service) visitorState(ctx context.Context, sc *scope) (VisitorState, error) {
	st := VisitorState{ID: sc.visitor.ID, Verified: sc.visitor.Verified()}
	if sc.visitor.ContactID == nil {
		return st, nil
	}
	c, err := s.d.Contacts.Get(ctx, *sc.visitor.ContactID)
	if err != nil {
		return st, err
	}
	st.HasName, st.HasEmail, st.HasPhone = c.Name != nil, c.Email != nil, c.Phone != nil
	_, err = s.d.Conversations.Latest(ctx, sc.inbox.ID, c.ID)
	switch {
	case err == nil:
		st.HasConversation = true
	case !errors.Is(err, domain.ErrNotFound):
		return st, err
	}
	return st, nil
}

// Thread is the current conversation of a visitor and a page of its messages, newest
// last. Conversation is nil when the visitor has not written yet.
type Thread struct {
	Conversation *Conversation
	Messages     []Message
	More         bool
	SeenSeq      int64
	Agents       map[uuid.UUID]string
}

// GetThread returns the latest conversation of the visitor in the inbox and the messages
// before seq (0: the newest page).
func (s *Service) GetThread(ctx context.Context, c Caller, before int64) (Thread, error) {
	var out Thread
	err := s.visit(ctx, c, func(ctx context.Context, sc *scope) error {
		if err := sc.requireIdentity(); err != nil {
			return err
		}
		if sc.visitor.ContactID == nil {
			return nil
		}
		conv, err := s.d.Conversations.Latest(ctx, sc.inbox.ID, *sc.visitor.ContactID)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		msgs, more, err := s.d.Conversations.Messages(ctx, sc.inbox.ID, *sc.visitor.ContactID, conv.ID, before, 0, PageSize)
		if err != nil {
			return err
		}
		seen, err := s.d.Repo.SeenSeq(ctx, conv.ID)
		if err != nil {
			return err
		}
		names, err := s.senderNames(ctx, msgs)
		if err != nil {
			return err
		}
		if err := s.withSurveys(ctx, conv.ID, msgs); err != nil {
			return err
		}
		out = Thread{Conversation: &conv, Messages: msgs, More: more, SeenSeq: seen, Agents: names}
		return nil
	})
	return out, err
}

// senderNames are the names of the people who wrote the outgoing messages.
func (s *Service) senderNames(ctx context.Context, msgs []Message) (map[uuid.UUID]string, error) {
	var ids []uuid.UUID
	for _, m := range msgs {
		if !m.Incoming && m.SenderID != nil && !slices.Contains(ids, *m.SenderID) {
			ids = append(ids, *m.SenderID)
		}
	}
	if len(ids) == 0 {
		return map[uuid.UUID]string{}, nil
	}
	return s.d.Agents.Names(ctx, ids)
}

// SendInput is a message of the visitor. ClientMessageID makes a retry safe.
type SendInput struct {
	ClientMessageID uuid.UUID
	Body            string
	Meta            domain.Meta
	// Files are the visitor's uploads to send with the message (spec 0029); the text may
	// then be empty.
	Files []uuid.UUID
	// ReplyTo is the message of the conversation the visitor quotes (spec 0055).
	ReplyTo *uuid.UUID
	// Option is the option of a message with options the visitor tapped (spec 0062); Body
	// is then its title.
	Option *OptionPick
}

// Sent is the answer to a message. Ignored: the contact is blocked and the message was
// dropped without telling the visitor (spec 0007). AskEmail: show the card that asks for
// an email, once per conversation.
type Sent struct {
	Message        Message
	ConversationID uuid.UUID
	Ignored        bool
	AskEmail       bool
}

// Send stores a message of the visitor in its conversation, creating the contact and the
// conversation if needed, in one transaction (spec 0028 §6).
func (s *Service) Send(ctx context.Context, c Caller, in SendInput) (Sent, error) {
	clean := cleanText
	if len(in.Files) > 0 {
		clean = cleanOptional
	}
	body, err := clean(in.Body)
	if err != nil {
		return Sent{}, err
	}
	if in.ClientMessageID == uuid.Nil {
		return Sent{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "client_message_id", Code: domain.CodeRequired}}}
	}
	var out Sent
	err = s.visit(ctx, c, func(ctx context.Context, sc *scope) error {
		if err := sc.requireIdentity(); err != nil {
			return err
		}
		if len(in.Files) > 0 && !s.filesOn(sc) {
			return domain.ErrAttachmentsDisabled
		}
		contact, err := s.ensureContact(ctx, sc)
		if err != nil {
			return err
		}
		now := s.d.Clock.Now()
		if _, err := s.d.Repo.TouchVisitor(ctx, sc.visitor.ID, cleanMeta(in.Meta), now.Add(domain.VisitorTTL), now); err != nil {
			return err
		}
		if contact.Blocked {
			out.Ignored = true
			return nil
		}
		m, conv, created, err := s.d.Conversations.Record(ctx, Incoming{
			Inbox: sc.inbox.ID, Contact: contact.ID, Connection: sc.widget.ConnectionID, Visitor: sc.visitor.ID,
			ProviderID: domain.ProviderMessageID(sc.visitor.ID, in.ClientMessageID), Body: body, Files: in.Files,
			ReplyTo: in.ReplyTo, Option: in.Option,
		})
		if err != nil {
			return err
		}
		out.Message, out.ConversationID = m, conv
		if created && sc.settings.EmailCollect && contact.Email == nil && !sc.visitor.Verified() {
			out.AskEmail, err = s.d.Repo.ClaimEmailAsk(ctx, conv, now)
		}
		return err
	})
	return out, err
}

// ContactInput is what the visitor typed in the form before the chat or in the email card.
// Prechat says the values come from the form, whose required fields are then checked.
type ContactInput struct {
	Name, Email, Phone string
	Prechat            bool
}

// UpdateContact fills the contact of the visitor (created if it has none). An email or
// phone another contact holds is kept out: the widget never joins two contacts (spec 0028 §5).
func (s *Service) UpdateContact(ctx context.Context, c Caller, in ContactInput) (VisitorState, error) {
	var out VisitorState
	err := s.visit(ctx, c, func(ctx context.Context, sc *scope) error {
		if err := sc.requireIdentity(); err != nil {
			return err
		}
		if in.Prechat {
			if err := checkPrechat(sc.settings, in); err != nil {
				return err
			}
		}
		contact, err := s.ensureContact(ctx, sc)
		if err != nil {
			return err
		}
		if !contact.Blocked {
			if _, err := s.d.Contacts.SetFields(ctx, contact.ID, in.Name, in.Email, in.Phone, false); err != nil {
				return err
			}
		}
		out, err = s.visitorState(ctx, sc)
		return err
	})
	return out, err
}

func checkPrechat(st domain.Settings, in ContactInput) error {
	var bad []domain.FieldError
	for _, f := range []struct {
		name  string
		mode  domain.FieldMode
		value string
	}{{"name", st.PrechatName, in.Name}, {"email", st.PrechatEmail, in.Email}, {"phone", st.PrechatPhone, in.Phone}} {
		if st.PrechatEnabled && f.mode == domain.FieldRequired && trim(f.value) == "" {
			bad = append(bad, domain.FieldError{Field: f.name, Code: domain.CodeRequired})
		}
	}
	if len(bad) > 0 {
		return &domain.ValidationError{Fields: bad}
	}
	return nil
}

// IdentifyInput is the user a site signed in its server: Hash is the HMAC of Identifier.
// ClaimsHash, when given, signs Identifier, Email and Phone together (spec 0065): then the
// email and phone count as proved by the site.
type IdentifyInput struct {
	Identifier, Hash   string
	Name, Email, Phone string
	ClaimsHash         string
}

// Identify links the visitor to the contact of a verified user of the site (W3). The
// visitor row is locked, so two calls at once leave one result. An anonymous visitor that
// already wrote keeps its conversation: its contact takes the verified identity, unless
// another contact has it already, which then wins.
func (s *Service) Identify(ctx context.Context, c Caller, in IdentifyInput) (VisitorState, error) {
	secrets, err := s.d.Connections.Secrets(ctx, c.Key)
	if err != nil {
		return VisitorState{}, err
	}
	if !secrets.Verify(in.Identifier, in.Hash, s.d.Clock.Now()) {
		return VisitorState{}, domain.ErrIdentityRequired
	}
	// A bad or missing claims signature leaves the email and phone as written, not refused.
	proved := in.ClaimsHash != "" && (in.Email != "" || in.Phone != "") &&
		secrets.VerifyClaims(in.Identifier, in.Email, in.Phone, in.ClaimsHash, s.d.Clock.Now())
	var out VisitorState
	err = s.visit(ctx, c, func(ctx context.Context, sc *scope) error {
		id := in.Identifier
		ext := domain.VerifiedExternalID(id)
		v := sc.visitor
		if v.VerifiedIdentifier == nil || *v.VerifiedIdentifier != id {
			var contact Contact
			var err error
			if v.ContactID != nil && v.VerifiedIdentifier == nil {
				contact, err = s.d.Contacts.Link(ctx, *v.ContactID, sc.widget.ConnectionID, ext)
			} else {
				contact, err = s.d.Contacts.Resolve(ctx, sc.widget.ConnectionID, ext)
			}
			if err != nil {
				return err
			}
			if sc.visitor, err = s.d.Repo.SetVisitorContact(ctx, v.ID, contact.ID, &id); err != nil {
				return err
			}
		}
		if in.Name != "" || in.Email != "" || in.Phone != "" {
			if _, err := s.d.Contacts.SetFields(ctx, *sc.visitor.ContactID, in.Name, in.Email, in.Phone, proved); err != nil {
				return err
			}
		}
		var err error
		out, err = s.visitorState(ctx, sc)
		return err
	})
	return out, err
}

// MarkSeen records that the visitor read the agent's messages up to seq: they turn read
// for the agents ("Visto").
func (s *Service) MarkSeen(ctx context.Context, c Caller, seq int64) error {
	return s.visit(ctx, c, func(ctx context.Context, sc *scope) error {
		conv, ok, err := s.current(ctx, sc)
		if err != nil || !ok {
			return err
		}
		if seq > conv.LastSeq {
			seq = conv.LastSeq
		}
		if seq <= 0 {
			return nil
		}
		if _, err := s.d.Repo.AdvanceSeen(ctx, conv.ID, seq); err != nil {
			return err
		}
		return s.d.Conversations.Read(ctx, sc.inbox.ID, *sc.visitor.ContactID, conv.ID, seq)
	})
}

// React puts, changes or removes (emoji "") the visitor's reaction to a message of the
// company in their current conversation (spec 0045).
func (s *Service) React(ctx context.Context, c Caller, message uuid.UUID, emoji string) error {
	return s.visit(ctx, c, func(ctx context.Context, sc *scope) error {
		conv, ok, err := s.current(ctx, sc)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrNotFound
		}
		return s.d.Conversations.React(ctx, sc.inbox.ID, *sc.visitor.ContactID, conv.ID, message, emoji)
	})
}

// SetTyping tells the agents the visitor started or stopped writing. Nothing is stored.
func (s *Service) SetTyping(ctx context.Context, c Caller, on bool) error {
	return s.visit(ctx, c, func(ctx context.Context, sc *scope) error {
		conv, ok, err := s.current(ctx, sc)
		if err != nil || !ok {
			return err
		}
		return s.d.Typing.VisitorTyping(ctx, sc.inbox.ID, conv.ID, *sc.visitor.ContactID, on)
	})
}

// EndConversation resolves the visitor's conversation when the widget allows it (W6).
func (s *Service) EndConversation(ctx context.Context, c Caller) (Conversation, error) {
	var out Conversation
	err := s.visit(ctx, c, func(ctx context.Context, sc *scope) error {
		if !sc.settings.EndConversation {
			return domain.ErrEndDisabled
		}
		conv, ok, err := s.current(ctx, sc)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrNotFound
		}
		out, err = s.d.Conversations.Resolve(ctx, sc.inbox.ID, *sc.visitor.ContactID, conv.ID, conv.Version)
		return err
	})
	return out, err
}

// Revoke ends the visitor's token (Omni.reset()).
func (s *Service) Revoke(ctx context.Context, c Caller) error {
	return s.visit(ctx, c, func(ctx context.Context, sc *scope) error {
		return s.d.Repo.RevokeVisitor(ctx, sc.visitor.ID, s.d.Clock.Now())
	})
}

// current is the latest conversation of the visitor; false when it has none.
func (s *Service) current(ctx context.Context, sc *scope) (Conversation, bool, error) {
	if err := sc.requireIdentity(); err != nil {
		return Conversation{}, false, err
	}
	if sc.visitor.ContactID == nil {
		return Conversation{}, false, nil
	}
	conv, err := s.d.Conversations.Latest(ctx, sc.inbox.ID, *sc.visitor.ContactID)
	if errors.Is(err, domain.ErrNotFound) {
		return Conversation{}, false, nil
	}
	return conv, err == nil, err
}

// Frame returns the frame-ancestors source list of the widget page for a key: the
// allowed sites, so a browser shows the frame on no other page (spec 0028 §5).
func (s *Service) Frame(ctx context.Context, key string) (string, error) {
	w, err := s.d.Connections.ByKey(ctx, key)
	if err != nil {
		return "", err
	}
	var out string
	err = s.d.Tx.WithTenant(ptenancy.WithTenantID(ctx, w.TenantID), func(ctx context.Context) error {
		in, err := s.d.Inboxes.ByConnection(ctx, w.ConnectionID)
		if errors.Is(err, domain.ErrNotFound) || (err == nil && in.Archived) {
			return domain.ErrDisabled
		}
		if err != nil {
			return err
		}
		st, err := s.d.Repo.Widget(ctx, w.ConnectionID)
		if err != nil {
			return err
		}
		out = domain.FrameAncestors(st.AllowedDomains)
		return nil
	})
	return out, err
}

// VisitorGrant is what a visitor's socket may see.
type VisitorGrant struct {
	TenantID, VisitorID, InboxID uuid.UUID
	ContactID                    uuid.UUID
}

// Grant checks a visitor's socket: a live token whose site is still allowed and that
// already has a contact (a visitor that never wrote has nothing to follow).
func (s *Service) Grant(ctx context.Context, c Caller) (VisitorGrant, error) {
	var out VisitorGrant
	err := s.visit(ctx, c, func(_ context.Context, sc *scope) error {
		if err := sc.requireIdentity(); err != nil {
			return err
		}
		if sc.visitor.ContactID == nil {
			return domain.ErrNotFound
		}
		out = VisitorGrant{TenantID: sc.widget.TenantID, VisitorID: sc.visitor.ID, InboxID: sc.inbox.ID, ContactID: *sc.visitor.ContactID}
		return nil
	})
	return out, err
}

// VisitorOf is the visitor of a contact for the conversation panel, in the transaction of
// ctx (the caller already checked the person may see the conversation). found is false when
// the contact never used the widget of the connection.
func (s *Service) VisitorOf(ctx context.Context, connection, contact uuid.UUID) (v VisitorPresence, found bool, err error) {
	v, err = s.d.Repo.VisitorOf(ctx, connection, contact, s.d.Clock.Now())
	if errors.Is(err, domain.ErrNotFound) {
		return VisitorPresence{}, false, nil
	}
	return v, err == nil, err
}

// VerifiedIdentifier is the identifier the site signed for the contact on the connection, ""
// when none, in the transaction of ctx (spec 0064 §5.4).
func (s *Service) VerifiedIdentifier(ctx context.Context, connection, contact uuid.UUID) (string, error) {
	v, err := s.d.Repo.VerifiedIdentifier(ctx, connection, contact)
	if errors.Is(err, domain.ErrNotFound) {
		return "", nil
	}
	return v, err
}

// VisitorsSeen records that the sockets of these visitors are open, in the transaction
// and company of ctx (the realtime module opens it).
func (s *Service) VisitorsSeen(ctx context.Context, visitors []uuid.UUID) error {
	if len(visitors) == 0 {
		return nil
	}
	return s.d.Repo.MarkOnline(ctx, visitors, s.d.Clock.Now().Add(OnlineFor))
}

// PurgeStale deletes, in every company, the visitors whose token expired or was revoked
// more than StaleAfter ago. Their contacts and conversations stay.
func (s *Service) PurgeStale(ctx context.Context) (int64, error) {
	var tenants []uuid.UUID
	err := s.d.Tx.WithoutTenant(ctx, "webchat: list companies to purge stale visitors", func(ctx context.Context) error {
		var err error
		tenants, err = s.d.Repo.TenantIDs(ctx)
		return err
	})
	if err != nil {
		return 0, err
	}
	before := s.d.Clock.Now().Add(-StaleAfter)
	var total int64
	for _, t := range tenants {
		err := s.d.Tx.WithTenant(withTenant(ctx, t), func(ctx context.Context) error {
			n, err := s.d.Repo.DeleteStale(ctx, before)
			total += n
			return err
		})
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

// withSurveys puts on each message that carries a satisfaction survey its state (spec 0079).
// Without the surveys module, or for a survey gone, the message stays as it was sent.
func (s *Service) withSurveys(ctx context.Context, conversation uuid.UUID, msgs []Message) error {
	if s.d.Surveys == nil {
		return nil
	}
	var ids []uuid.UUID
	for _, m := range msgs {
		if m.SurveyID != nil {
			ids = append(ids, *m.SurveyID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	got, err := s.d.Surveys.Surveys(ctx, conversation, ids)
	if err != nil {
		return err
	}
	for i := range msgs {
		if id := msgs[i].SurveyID; id != nil {
			if sv, ok := got[*id]; ok {
				msgs[i].Survey = &sv
				msgs[i].Body = withoutSurveyLink(msgs[i].Body)
			}
		}
	}
	return nil
}

// withoutSurveyLink drops the last line of a survey's message when it is the link to its
// public page: the card in the chat takes its place.
func withoutSurveyLink(body string) string {
	i := strings.LastIndex(body, "\n")
	if i < 0 || !strings.Contains(body[i+1:], "/survey/") {
		return body
	}
	return strings.TrimRight(body[:i], " \n")
}

// AnswerSurvey stores the visitor's rating and comment of a survey of its conversation, from
// the card in the chat (spec 0079).
func (s *Service) AnswerSurvey(ctx context.Context, c Caller, survey uuid.UUID, rating int, comment string) (Survey, error) {
	if s.d.Surveys == nil {
		return Survey{}, domain.ErrNotFound
	}
	var out Survey
	err := s.visit(ctx, c, func(ctx context.Context, sc *scope) error {
		conv, ok, err := s.current(ctx, sc)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrNotFound
		}
		out, err = s.d.Surveys.Answer(ctx, conv.ID, survey, rating, comment)
		return err
	})
	return out, err
}
