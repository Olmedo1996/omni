package http

import (
	"context"
	"errors"
	"net/http"

	"github.com/Olmedo1996/omni/internal/modules/search/app"
	"github.com/Olmedo1996/omni/internal/modules/search/domain"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
)

// UseCases are the use cases as the handler needs them (*app.Service). Each one checks its
// own permission: the handler does not.
type UseCases interface {
	Overview(ctx context.Context, text string, kinds []domain.Kind, limit int) (app.Overview, error)
	Messages(ctx context.Context, text string, f domain.Filters, cursor string, limit int) (app.MessagePage, error)
	Conversations(ctx context.Context, text string, f domain.Filters, cursor string, limit int) (app.ConversationPage, error)
	Contacts(ctx context.Context, text, cursor string, limit int) (app.ContactPage, error)
}

// Server implements the generated StrictServerInterface for the search tag.
type Server struct{ uc UseCases }

// NewServer returns the search HTTP server.
func NewServer(uc UseCases) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

// ToHTTP translates the domain errors of the use cases (spec 0032 §7). An *httpx.Error
// passes as it is; anything else is a 503.
func ToHTTP(err error) error {
	var he *httpx.Error
	var rl *domain.RateLimitedError
	switch {
	case errors.As(err, &he):
		return he
	case errors.As(err, &rl):
		return httpx.RateLimited(rl.RetryAfter)
	}
	for _, m := range []struct {
		err    error
		status int
		code   string
		detail string
	}{
		{domain.ErrQueryTooShort, http.StatusUnprocessableEntity, "query_too_short", "Type at least 2 characters, or a conversation number."},
		{domain.ErrInvalidCursor, http.StatusUnprocessableEntity, "invalid_cursor", "The cursor is not valid."},
		{domain.ErrInvalidFilter, http.StatusUnprocessableEntity, "invalid_filter", "A filter is not valid."},
		{domain.ErrForbidden, http.StatusForbidden, httpx.CodeForbidden, ""},
		{domain.ErrTimeout, http.StatusServiceUnavailable, "search_timeout", "The search took too long. Add words or a date filter."},
	} {
		if errors.Is(err, m.err) {
			return httpx.NewError(m.status, m.code, m.detail)
		}
	}
	return httpx.ServiceUnavailable(err)
}

// sectionError is the code of an overview section that did not come.
func sectionError(err error) *SearchSectionError {
	if err == nil {
		return nil
	}
	code := SearchSectionError("unavailable")
	switch {
	case errors.Is(err, domain.ErrTimeout):
		code = "search_timeout"
	case errors.Is(err, domain.ErrForbidden):
		code = "forbidden"
	}
	return &code
}

// SearchOverview handles GET /api/v1/search.
func (s *Server) SearchOverview(ctx context.Context, r SearchOverviewRequestObject) (SearchOverviewResponseObject, error) {
	var kinds []domain.Kind
	if r.Params.Types != nil {
		for _, k := range *r.Params.Types {
			kinds = append(kinds, domain.Kind(k))
		}
	}
	o, err := s.uc.Overview(ctx, r.Params.Q, kinds, deref(r.Params.Limit))
	if err != nil {
		return nil, ToHTTP(err)
	}
	var out SearchOverview200JSONResponse
	if c := o.Conversations; c != nil {
		out.Conversations = &struct {
			Error      *SearchSectionError  `json:"error,omitempty"`
			Items      []SearchConversation `json:"items"`
			NextCursor *string              `json:"next_cursor"`
		}{Error: sectionError(c.Err), Items: conversations(c.Page.Items), NextCursor: next(c.Page.Next)}
	}
	if m := o.Messages; m != nil {
		out.Messages = &struct {
			Error      *SearchSectionError `json:"error,omitempty"`
			Items      []SearchMessage     `json:"items"`
			NextCursor *string             `json:"next_cursor"`
		}{Error: sectionError(m.Err), Items: messages(m.Page.Items), NextCursor: next(m.Page.Next)}
	}
	if c := o.Contacts; c != nil {
		out.Contacts = &struct {
			Error      *SearchSectionError `json:"error,omitempty"`
			Items      []SearchContact     `json:"items"`
			NextCursor *string             `json:"next_cursor"`
		}{Error: sectionError(c.Err), Items: contacts(c.Page.Items), NextCursor: next(c.Page.Next)}
	}
	return out, nil
}

// SearchMessages handles GET /api/v1/search/messages.
func (s *Server) SearchMessages(ctx context.Context, r SearchMessagesRequestObject) (SearchMessagesResponseObject, error) {
	p := r.Params
	f := domain.Filters{Since: p.Since, Until: p.Until, Inboxes: deref(p.InboxIds), AgentID: p.AgentId, Statuses: statuses(p.Status)}
	if p.From != nil {
		f.Sender = domain.Sender(*p.From)
	}
	page, err := s.uc.Messages(ctx, p.Q, f, deref(p.Cursor), deref(p.Limit))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SearchMessages200JSONResponse{Items: messages(page.Items), NextCursor: next(page.Next)}, nil
}

// SearchConversations handles GET /api/v1/search/conversations.
func (s *Server) SearchConversations(ctx context.Context, r SearchConversationsRequestObject) (SearchConversationsResponseObject, error) {
	p := r.Params
	f := domain.Filters{Since: p.Since, Until: p.Until, Inboxes: deref(p.InboxIds), Statuses: statuses(p.Status)}
	page, err := s.uc.Conversations(ctx, p.Q, f, deref(p.Cursor), deref(p.Limit))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SearchConversations200JSONResponse{Items: conversations(page.Items), NextCursor: next(page.Next)}, nil
}

// SearchContacts handles GET /api/v1/search/contacts.
func (s *Server) SearchContacts(ctx context.Context, r SearchContactsRequestObject) (SearchContactsResponseObject, error) {
	page, err := s.uc.Contacts(ctx, r.Params.Q, deref(r.Params.Cursor), deref(r.Params.Limit))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SearchContacts200JSONResponse{Items: contacts(page.Items), NextCursor: next(page.Next)}, nil
}

func messages(in []app.MessageResult) []SearchMessage {
	out := make([]SearchMessage, len(in))
	for i, m := range in {
		ranges := make([]SearchRange, len(m.Snippet.Ranges))
		for j, r := range m.Snippet.Ranges {
			ranges[j] = SearchRange{Start: r.Start, End: r.End}
		}
		out[i] = SearchMessage{
			Id: m.ID, ConversationId: m.ConversationID, ConversationNumber: m.Number, Seq: m.Seq, InboxId: m.InboxID,
			ConversationStatus: SearchConversationStatus(m.Status), ContactId: m.ContactID, ContactName: m.ContactName,
			Kind: SearchMessageKind(m.Kind), SenderType: SearchMessageSenderType(m.SenderType), SenderId: m.SenderID,
			SenderLabel: m.SenderLabel, CreatedAt: m.CreatedAt, AttachmentName: m.AttachmentName,
			Snippet: SearchSnippet{Text: m.Snippet.Text, CutStart: m.Snippet.CutStart, CutEnd: m.Snippet.CutEnd, Ranges: ranges},
		}
	}
	return out
}

func conversations(in []app.ConversationHit) []SearchConversation {
	out := make([]SearchConversation, len(in))
	for i, c := range in {
		out[i] = SearchConversation{
			Id: c.ID, Number: c.Number, InboxId: c.InboxID, Status: SearchConversationStatus(c.Status),
			ContactId: c.ContactID, ContactName: c.ContactName, AssigneeId: c.AssigneeID, LastActivityAt: c.LastActivityAt,
		}
	}
	return out
}

func contacts(in []app.ContactHit) []SearchContact {
	out := make([]SearchContact, len(in))
	for i, c := range in {
		out[i] = SearchContact{Id: c.ID, Name: c.Name, Email: c.Email, Phone: c.Phone, Blocked: c.Blocked, Conversations: c.Conversations}
	}
	return out
}

func statuses(in *[]SearchConversationStatus) []string {
	if in == nil {
		return nil
	}
	out := make([]string, len(*in))
	for i, s := range *in {
		out[i] = string(s)
	}
	return out
}

func next(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
