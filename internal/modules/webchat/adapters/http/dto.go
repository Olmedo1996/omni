package http

import (
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/webchat/app"
)

type prechatJSON struct {
	Enabled bool   `json:"enabled"`
	Message string `json:"message"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	Phone   string `json:"phone"`
}

type agentJSON struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type configJSON struct {
	InboxName       string      `json:"inbox_name"`
	Color           string      `json:"color"`
	WelcomeTitle    string      `json:"welcome_title"`
	WelcomeTagline  string      `json:"welcome_tagline"`
	ReplyTime       string      `json:"reply_time"`
	Position        string      `json:"position"`
	Locale          string      `json:"locale"`
	Prechat         prechatJSON `json:"prechat"`
	EmailCollect    bool        `json:"email_collect"`
	EndConversation bool        `json:"end_conversation"`
	HMACRequired    bool        `json:"hmac_required"`
	Online          bool        `json:"online"`
	Agents          []agentJSON `json:"agents"`
	// Spec 0029: whether the visitor may attach files, the largest one and the kinds taken.
	AllowAttachments bool     `json:"allow_attachments"`
	MaxBytes         int64    `json:"max_bytes"`
	AcceptedKinds    []string `json:"accepted_kinds"`
}

type visitorJSON struct {
	ID              uuid.UUID `json:"id"`
	Verified        bool      `json:"verified"`
	HasName         bool      `json:"has_name"`
	HasEmail        bool      `json:"has_email"`
	HasPhone        bool      `json:"has_phone"`
	HasConversation bool      `json:"has_conversation"`
}

// sessionJSON: token is null when the page keeps the token it sent.
type sessionJSON struct {
	Token     *string     `json:"token"`
	WidgetURL string      `json:"widget_url"`
	Config    configJSON  `json:"config"`
	Visitor   visitorJSON `json:"visitor"`
}

type conversationJSON struct {
	ID       uuid.UUID `json:"id"`
	Status   string    `json:"status"`
	Resolved bool      `json:"resolved"`
	LastSeq  int64     `json:"last_seq"`
}

type messageJSON struct {
	ID         uuid.UUID `json:"id"`
	Seq        int64     `json:"seq"`
	From       string    `json:"from"`
	Body       string    `json:"body"`
	SenderName *string   `json:"sender_name"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
	// Attachments are the files of the message, in order (spec 0029).
	Attachments []fileJSON `json:"attachments"`
	// Reactions: the visitor's ("visitor") and the company's ("agent"), spec 0045.
	Reactions []reactionJSON `json:"reactions"`
	// ReplyTo is the message this one quotes (spec 0055), absent for none.
	ReplyTo *quoteJSON `json:"reply_to,omitempty"`
	// Edited and Deleted (spec 0055): a deleted message has no text nor files.
	Edited  bool `json:"edited,omitempty"`
	Deleted bool `json:"deleted,omitempty"`
	// Options are the choices of a message with options (spec 0062); chosen_key is the
	// one the visitor chose last.
	Options   []optionJSON `json:"options,omitempty"`
	ChosenKey *string      `json:"chosen_key,omitempty"`
	// Survey is the satisfaction survey the message carries (spec 0079).
	Survey *surveyJSON `json:"survey,omitempty"`
}

type surveyJSON struct {
	ID        uuid.UUID `json:"id"`
	Open      bool      `json:"open"`
	ExpiresAt time.Time `json:"expires_at"`
	Rating    *int      `json:"rating"`
	Comment   string    `json:"comment"`
}

func toSurvey(s app.Survey) surveyJSON {
	return surveyJSON{ID: s.ID, Open: s.Open, ExpiresAt: s.ExpiresAt.UTC(), Rating: s.Rating, Comment: s.Comment}
}

type optionJSON struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

type quoteJSON struct {
	Available bool       `json:"available"`
	MessageID *uuid.UUID `json:"message_id,omitempty"`
	From      string     `json:"from,omitempty"`
	Excerpt   string     `json:"excerpt,omitempty"`
}

type reactionJSON struct {
	Emoji string `json:"emoji"`
	From  string `json:"from"`
}

type fileJSON struct {
	ID            uuid.UUID `json:"id"`
	Kind          string    `json:"kind"`
	Filename      string    `json:"filename"`
	ContentType   string    `json:"content_type"`
	Size          int64     `json:"size"`
	Status        string    `json:"status,omitempty"`
	FailureReason string    `json:"failure_reason,omitempty"`
}

type threadJSON struct {
	Conversation *conversationJSON `json:"conversation"`
	Messages     []messageJSON     `json:"messages"`
	More         bool              `json:"more"`
	SeenSeq      int64             `json:"seen_seq"`
}

// sentResponse: message is null when the message was dropped (blocked contact), which the
// widget shows as sent like any other (spec 0007).
type sentResponse struct {
	Message        *messageJSON `json:"message"`
	ConversationID *uuid.UUID   `json:"conversation_id"`
	AskEmail       bool         `json:"ask_email"`
}

func toSession(s app.Session, widgetURL string) sessionJSON {
	out := sessionJSON{WidgetURL: widgetURL, Visitor: toVisitor(s.Visitor), Config: toConfig(s.Config)}
	if s.Token != "" {
		out.Token = &s.Token
	}
	return out
}

func toConfig(c app.PublicConfig) configJSON {
	st := c.Settings
	out := configJSON{
		InboxName: c.InboxName, Color: st.Color, WelcomeTitle: st.WelcomeTitle, WelcomeTagline: st.WelcomeTagline,
		ReplyTime: st.ReplyTime, Position: st.Position, Locale: st.Locale,
		Prechat: prechatJSON{
			Enabled: st.PrechatEnabled, Message: st.PrechatMessage,
			Name: string(st.PrechatName), Email: string(st.PrechatEmail), Phone: string(st.PrechatPhone),
		},
		EmailCollect: st.EmailCollect, EndConversation: st.EndConversation, HMACRequired: st.HMACRequired,
		Online: c.Online, Agents: make([]agentJSON, 0, len(c.Agents)),
		AllowAttachments: c.Attachments, MaxBytes: c.MaxBytes, AcceptedKinds: c.AcceptedKinds,
	}
	if out.AcceptedKinds == nil {
		out.AcceptedKinds = []string{}
	}
	for _, a := range c.Agents {
		out.Agents = append(out.Agents, agentJSON{ID: a.ID, Name: a.Name})
	}
	return out
}

func toVisitor(v app.VisitorState) visitorJSON {
	return visitorJSON{
		ID: v.ID, Verified: v.Verified, HasName: v.HasName, HasEmail: v.HasEmail, HasPhone: v.HasPhone,
		HasConversation: v.HasConversation,
	}
}

func toConversation(c app.Conversation) conversationJSON {
	return conversationJSON{ID: c.ID, Status: c.Status, Resolved: c.Resolved, LastSeq: c.LastSeq}
}

func toMessage(m app.Message, names map[uuid.UUID]string) messageJSON {
	out := messageJSON{
		ID: m.ID, Seq: m.Seq, From: "agent", Body: m.Body, Status: m.Delivery, CreatedAt: m.CreatedAt.UTC(),
		Attachments: make([]fileJSON, 0, len(m.Attachments)), Reactions: make([]reactionJSON, 0, len(m.Reactions)),
		Edited: m.Edited, Deleted: m.Deleted, ChosenKey: m.ChosenKey,
	}
	for _, o := range m.Options {
		out.Options = append(out.Options, optionJSON{Key: o.Key, Title: o.Title, Description: o.Description})
	}
	if m.Survey != nil {
		sv := toSurvey(*m.Survey)
		out.Survey = &sv
	}
	for _, r := range m.Reactions {
		from := "agent"
		if r.Visitor {
			from = "visitor"
		}
		out.Reactions = append(out.Reactions, reactionJSON{Emoji: r.Emoji, From: from})
	}
	for _, f := range m.Attachments {
		out.Attachments = append(out.Attachments, toFile(f))
	}
	if q := m.Quote; q != nil {
		out.ReplyTo = &quoteJSON{Available: q.Available}
		if q.Available {
			out.ReplyTo.MessageID, out.ReplyTo.From, out.ReplyTo.Excerpt = q.MessageID, "agent", q.Excerpt
			if q.Visitor {
				out.ReplyTo.From = "visitor"
			}
		}
	}
	if m.Incoming {
		out.From = "visitor"
	} else if m.SenderID != nil {
		if n, ok := names[*m.SenderID]; ok {
			out.SenderName = &n
		}
	}
	return out
}

func toFile(f app.File) fileJSON {
	return fileJSON{
		ID: f.ID, Kind: f.Kind, Filename: f.Filename, ContentType: f.ContentType, Size: f.Size,
		Status: f.Status, FailureReason: f.FailureReason,
	}
}

func toThread(t app.Thread) threadJSON {
	out := threadJSON{Messages: make([]messageJSON, 0, len(t.Messages)), More: t.More, SeenSeq: t.SeenSeq}
	if t.Conversation != nil {
		c := toConversation(*t.Conversation)
		out.Conversation = &c
	}
	for _, m := range t.Messages {
		out.Messages = append(out.Messages, toMessage(m, t.Agents))
	}
	return out
}
