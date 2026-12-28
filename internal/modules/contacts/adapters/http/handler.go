package http

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/app"
	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/listfilter"
)

// MaxBodyBytes is the largest request body: a contact or a note is text.
const MaxBodyBytes = 32 << 10

// UseCases are the contact use cases as the handler needs them (*app.Service). Each one
// checks its own permission: the handler does not.
type UseCases interface {
	List(ctx context.Context, in app.ListInput) (app.ContactPage, error)
	SetConsent(ctx context.Context, id uuid.UUID, status, note string) (app.ContactView, error)
	ConsentEvents(ctx context.Context, id uuid.UUID) ([]app.ConsentEvent, error)
	Block(ctx context.Context, id uuid.UUID, reason string) (app.ContactView, error)
	Unblock(ctx context.Context, id uuid.UUID) (app.ContactView, error)
	SetAttributes(ctx context.Context, id uuid.UUID, r customattrs.Request) (app.ContactView, error)
	Delete(ctx context.Context, id uuid.UUID) error
	Restore(ctx context.Context, id uuid.UUID) (app.ContactView, error)
	Erase(ctx context.Context, id uuid.UUID, confirm bool) error
	ListNotes(ctx context.Context, contact uuid.UUID, cursor string) (app.NotePage, error)
	CreateNote(ctx context.Context, contact uuid.UUID, body string) (app.NoteView, error)
	UpdateNote(ctx context.Context, contact, note uuid.UUID, body string) (app.NoteView, error)
	DeleteNote(ctx context.Context, contact, note uuid.UUID) error
	ListMemories(ctx context.Context, contact uuid.UUID) ([]app.MemoryView, error)
	CreateMemory(ctx context.Context, contact uuid.UUID, text string) (app.MemoryView, error)
	UpdateMemory(ctx context.Context, contact, memory uuid.UUID, version int32, text string) (app.MemoryView, error)
	DeleteMemory(ctx context.Context, contact, memory uuid.UUID) error
	History(ctx context.Context, contact uuid.UUID, cursor string) (app.EventPage, error)
	Create(ctx context.Context, in app.CreateInput) (app.ContactView, error)
	Get(ctx context.Context, id uuid.UUID) (app.ContactView, error)
	Update(ctx context.Context, id uuid.UUID, version int, in app.UpdateInput) (app.ContactView, error)
	PreviewMerge(ctx context.Context, keptID, otherID uuid.UUID) (app.MergePreview, error)
	Merge(ctx context.Context, keptID uuid.UUID, in app.MergeInput) (app.ContactView, error)
	UndoMerge(ctx context.Context, keptID, mergeID uuid.UUID) (app.UndoResult, error)
	Merges(ctx context.Context, keptID uuid.UUID) ([]app.MergeView, error)
	ListDuplicates(ctx context.Context, cursor string) (app.DuplicatePage, error)
	ContactDuplicates(ctx context.Context, contactID uuid.UUID) ([]app.DuplicateView, error)
	DismissDuplicate(ctx context.Context, id uuid.UUID) error
	Settings(ctx context.Context) (domain.Settings, error)
	SaveSettings(ctx context.Context, autoMerge bool, version int) (domain.Settings, error)
}

// Server implements the generated StrictServerInterface for the contacts tag.
//
// Errors are returned as *httpx.Error: httpx.ResponseErrorHandler writes the problem with
// instance, request_id and trace_id. Errors from Authorize already are *httpx.Error.
type Server struct{ uc UseCases }

// NewServer returns the contacts HTTP server.
func NewServer(uc UseCases) *Server { return &Server{uc: uc} }

var _ StrictServerInterface = (*Server)(nil)

// BodyLimit rejects request bodies over MaxBodyBytes.
func BodyLimit(next http.Handler) http.Handler { return http.MaxBytesHandler(next, MaxBodyBytes) }

// ToHTTP translates the domain errors of the use cases. An *httpx.Error passes as it is.
// Anything else is a 503: the database or a dependency. No message here carries an email,
// a phone or a name: the problem body and the log line must stay free of personal data.
func ToHTTP(err error) error {
	var he *httpx.Error
	var ve *domain.ValidationError
	var rl *domain.RateLimitedError
	var dup *domain.DuplicateError
	var open *domain.OpenConversationError
	if e, ok := customattrs.HTTPError(err); ok {
		return e
	}
	if e, ok := listfilter.HTTPError(err); ok {
		return e
	}
	switch {
	case errors.As(err, &open):
		e := httpx.NewError(http.StatusConflict, "merge_open_conversation", "Both contacts have an active conversation in the same inbox. Resolve one first.")
		ids := make([]string, len(open.InboxIDs))
		for i, id := range open.InboxIDs {
			ids[i] = id.String()
		}
		e.Meta = map[string]string{"inbox_ids": strings.Join(ids, ",")}
		return e
	case errors.Is(err, app.ErrMergeUnavailable):
		return httpx.ServiceUnavailable(err)
	case errors.As(err, &he):
		return he
	case errors.As(err, &ve):
		fields := make([]httpx.FieldError, len(ve.Fields))
		for i, f := range ve.Fields {
			fields[i] = httpx.FieldError{Field: f.Field, Code: f.Code}
		}
		return httpx.Validation(fields...)
	case errors.As(err, &rl):
		return httpx.RateLimited(rl.RetryAfter)
	case errors.As(err, &dup):
		if dup.Deleted {
			return httpx.NewError(http.StatusConflict, "duplicate_deleted_contact", "A deleted contact has that email or phone.")
		}
		e := httpx.NewError(http.StatusConflict, "duplicate_contact", "Another contact has that email or phone.")
		e.Meta = map[string]string{"contact_id": dup.ExistingID.String()}
		return e
	}
	for _, m := range []struct {
		err    error
		status int
		code   string
		detail string
	}{
		{domain.ErrNotFound, http.StatusNotFound, httpx.CodeNotFound, ""},
		{domain.ErrVersionConflict, http.StatusConflict, "version_conflict", "Someone changed this contact. Reload."},
		{domain.ErrContactDeleted, http.StatusConflict, "contact_deleted", "The contact is deleted. Restore it first."},
		{domain.ErrContactErased, http.StatusConflict, "contact_erased", "The personal data of this contact was removed."},
		{domain.ErrInvalidCursor, http.StatusUnprocessableEntity, "invalid_cursor", "The cursor is not valid. Start again."},
		{domain.ErrContactMerged, http.StatusConflict, "contact_merged", "The contact was merged into another one."},
		{domain.ErrSameContact, http.StatusUnprocessableEntity, "same_contact", "A contact cannot be merged with itself."},
		{domain.ErrMergeNotUndoable, http.StatusConflict, "merge_not_undoable", "This merge can no longer be undone."},
		{domain.ErrDuplicateClosed, http.StatusConflict, "duplicate_closed", "This pair was already decided."},
	} {
		if errors.Is(err, m.err) {
			return httpx.NewError(m.status, m.code, m.detail)
		}
	}
	return httpx.ServiceUnavailable(err)
}

func badBody() error { return httpx.BadRequest("A JSON body is required.") }

func etag(version int) *string {
	s := `"` + strconv.Itoa(version) + `"`
	return &s
}

func toContact(v app.ContactView) Contact {
	out := Contact{
		Id: v.ID, Name: v.Name, Email: v.Email, Phone: v.Phone, Blocked: v.IsBlocked(), BlockedAt: v.BlockedAt,
		BlockReason: v.BlockReason, Deleted: v.IsDeleted(), Erased: v.IsErased(), Version: v.Version,
		Identities: make([]ContactIdentity, len(v.Identities)), CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt,
		CustomAttributes: v.CustomAttributes, MarketingConsent: ContactMarketingConsent(v.MarketingConsent),
		MarketingConsentAt: v.MarketingConsentAt,
	}
	if out.MarketingConsent == "" {
		out.MarketingConsent = ContactMarketingConsentUnknown
	}
	if out.CustomAttributes == nil {
		out.CustomAttributes = AttributeValues{}
	}
	if v.MergedIntoID != nil {
		out.MergedIntoId = v.MergedIntoID
		out.MergedAt = v.MergedAt
	}
	if v.BlockedBy != nil {
		out.BlockedBy = &UserRef{UserId: *v.BlockedBy, DisplayName: v.BlockedByName}
	}
	for i, id := range v.Identities {
		out.Identities[i] = ContactIdentity{
			Id: id.ID, ConnectionId: id.ConnectionID, Provider: id.Provider, ConnectionLabel: id.Label,
			ExternalId: id.ExternalID, CreatedAt: id.CreatedAt,
		}
	}
	return out
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// CreateContact implements POST /api/v1/contacts.
func (s *Server) CreateContact(ctx context.Context, req CreateContactRequestObject) (CreateContactResponseObject, error) {
	b := req.Body
	if b == nil {
		return nil, badBody()
	}
	v, err := s.uc.Create(ctx, app.CreateInput{Name: deref(b.Name), Email: deref(b.Email), Phone: deref(b.Phone)})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateContact201JSONResponse{Body: toContact(v), Headers: CreateContact201ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// GetContact implements GET /api/v1/contacts/{id}.
func (s *Server) GetContact(ctx context.Context, req GetContactRequestObject) (GetContactResponseObject, error) {
	v, err := s.uc.Get(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetContact200JSONResponse{Body: toContact(v), Headers: GetContact200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// UpdateContact implements PATCH /api/v1/contacts/{id}.
func (s *Server) UpdateContact(ctx context.Context, req UpdateContactRequestObject) (UpdateContactResponseObject, error) {
	// The header is checked before the body: a missing If-Match is a 428 whatever it says.
	version, herr := httpx.ParseIfMatchValue(deref(req.Params.IfMatch))
	if herr != nil {
		return nil, herr
	}
	b := req.Body
	if b == nil {
		return nil, badBody()
	}
	v, err := s.uc.Update(ctx, req.Id, version, app.UpdateInput{Name: b.Name, Email: b.Email, Phone: b.Phone})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateContact200JSONResponse{Body: toContact(v), Headers: UpdateContact200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// SetContactAttributes implements PATCH /api/v1/contacts/{id}/attributes.
func (s *Server) SetContactAttributes(ctx context.Context, req SetContactAttributesRequestObject) (SetContactAttributesResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	var set map[string]any
	var unset []string
	if req.Body.Set != nil {
		set = *req.Body.Set
	}
	if req.Body.Unset != nil {
		unset = *req.Body.Unset
	}
	r, err := customattrs.RequestFrom(set, unset)
	if err != nil {
		return nil, ToHTTP(err)
	}
	v, err := s.uc.SetAttributes(ctx, req.Id, r)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SetContactAttributes200JSONResponse(toContact(v)), nil
}

// ListContacts implements GET /api/v1/contacts.
func (s *Server) ListContacts(ctx context.Context, req ListContactsRequestObject) (ListContactsResponseObject, error) {
	p := req.Params
	in := app.ListInput{Q: deref(p.Q), Blocked: p.Blocked, Deleted: p.Deleted != nil && *p.Deleted, Cursor: deref(p.Cursor)}
	if p.Filter != nil {
		filter, err := listfilter.Parse(*p.Filter)
		if err != nil {
			return nil, ToHTTP(err)
		}
		in.Filter = filter
	}
	if p.Sort != nil {
		in.Sort = string(*p.Sort)
	}
	if p.Limit != nil {
		in.Limit = *p.Limit
	}
	page, err := s.uc.List(ctx, in)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListContacts200JSONResponse{Items: make([]ContactSummary, len(page.Items))}
	for i, c := range page.Items {
		out.Items[i] = ContactSummary{
			Id: c.ID, Name: c.Name, Email: c.Email, Phone: c.Phone, Blocked: c.IsBlocked(), Deleted: c.IsDeleted(), CreatedAt: c.CreatedAt,
		}
	}
	if page.NextCursor != "" {
		out.NextCursor = &page.NextCursor
	}
	return out, nil
}

// BlockContact implements POST /api/v1/contacts/{id}/block.
func (s *Server) BlockContact(ctx context.Context, req BlockContactRequestObject) (BlockContactResponseObject, error) {
	reason := ""
	if req.Body != nil {
		reason = deref(req.Body.Reason)
	}
	v, err := s.uc.Block(ctx, req.Id, reason)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return BlockContact200JSONResponse{Body: toContact(v), Headers: BlockContact200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// SetContactConsent implements PUT /api/v1/contacts/{id}/consent (spec 0059).
func (s *Server) SetContactConsent(ctx context.Context, req SetContactConsentRequestObject) (SetContactConsentResponseObject, error) {
	v, err := s.uc.SetConsent(ctx, req.Id, string(req.Body.Status), deref(req.Body.Note))
	if err != nil {
		return nil, ToHTTP(err)
	}
	return SetContactConsent200JSONResponse{Body: toContact(v), Headers: SetContactConsent200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// ListContactConsentEvents implements GET /api/v1/contacts/{id}/consent-events.
func (s *Server) ListContactConsentEvents(ctx context.Context, req ListContactConsentEventsRequestObject) (ListContactConsentEventsResponseObject, error) {
	list, err := s.uc.ConsentEvents(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListContactConsentEvents200JSONResponse{Items: make([]ConsentEvent, len(list))}
	for i, e := range list {
		out.Items[i] = ConsentEvent{Id: e.ID, Status: ConsentEventStatus(e.Status), Source: ConsentEventSource(e.Source),
			Note: e.Note, CreatedAt: e.CreatedAt}
		if e.ActorID != nil {
			out.Items[i].Actor = &UserRef{UserId: *e.ActorID, DisplayName: e.ActorName}
		}
	}
	return out, nil
}

// UnblockContact implements POST /api/v1/contacts/{id}/unblock.
func (s *Server) UnblockContact(ctx context.Context, req UnblockContactRequestObject) (UnblockContactResponseObject, error) {
	v, err := s.uc.Unblock(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UnblockContact200JSONResponse{Body: toContact(v), Headers: UnblockContact200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// DeleteContact implements DELETE /api/v1/contacts/{id}.
func (s *Server) DeleteContact(ctx context.Context, req DeleteContactRequestObject) (DeleteContactResponseObject, error) {
	if err := s.uc.Delete(ctx, req.Id); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteContact204Response{}, nil
}

// RestoreContact implements POST /api/v1/contacts/{id}/restore.
func (s *Server) RestoreContact(ctx context.Context, req RestoreContactRequestObject) (RestoreContactResponseObject, error) {
	v, err := s.uc.Restore(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return RestoreContact200JSONResponse{Body: toContact(v), Headers: RestoreContact200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// EraseContact implements POST /api/v1/contacts/{id}/erase.
func (s *Server) EraseContact(ctx context.Context, req EraseContactRequestObject) (EraseContactResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	if err := s.uc.Erase(ctx, req.Id, req.Body.Confirm); err != nil {
		return nil, ToHTTP(err)
	}
	return EraseContact204Response{}, nil
}

func toNote(n app.NoteView) ContactNote {
	return ContactNote{
		Id: n.ID, Body: n.Body, Author: UserRef{UserId: n.AuthorID, DisplayName: n.AuthorName},
		CreatedAt: n.CreatedAt, EditedAt: n.EditedAt,
	}
}

// ListContactNotes implements GET /api/v1/contacts/{id}/notes.
func (s *Server) ListContactNotes(ctx context.Context, req ListContactNotesRequestObject) (ListContactNotesResponseObject, error) {
	page, err := s.uc.ListNotes(ctx, req.Id, deref(req.Params.Cursor))
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListContactNotes200JSONResponse{Items: make([]ContactNote, len(page.Items))}
	for i, n := range page.Items {
		out.Items[i] = toNote(n)
	}
	if page.NextCursor != "" {
		out.NextCursor = &page.NextCursor
	}
	return out, nil
}

// CreateContactNote implements POST /api/v1/contacts/{id}/notes.
func (s *Server) CreateContactNote(ctx context.Context, req CreateContactNoteRequestObject) (CreateContactNoteResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	n, err := s.uc.CreateNote(ctx, req.Id, req.Body.Body)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateContactNote201JSONResponse(toNote(n)), nil
}

// UpdateContactNote implements PATCH /api/v1/contacts/{id}/notes/{note_id}.
func (s *Server) UpdateContactNote(ctx context.Context, req UpdateContactNoteRequestObject) (UpdateContactNoteResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	n, err := s.uc.UpdateNote(ctx, req.Id, req.NoteId, req.Body.Body)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateContactNote200JSONResponse(toNote(n)), nil
}

// DeleteContactNote implements DELETE /api/v1/contacts/{id}/notes/{note_id}.
func (s *Server) DeleteContactNote(ctx context.Context, req DeleteContactNoteRequestObject) (DeleteContactNoteResponseObject, error) {
	if err := s.uc.DeleteNote(ctx, req.Id, req.NoteId); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteContactNote204Response{}, nil
}

func toMemory(m app.MemoryView) ContactMemory {
	out := ContactMemory{
		Id: m.ID, Text: m.Text, Source: ContactMemorySource(m.Source), ConversationId: m.ConversationID,
		Version: m.Version, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
	if m.UpdatedBy != nil {
		out.UpdatedBy = &UserRef{UserId: *m.UpdatedBy, DisplayName: m.UpdatedByName}
	}
	return out
}

// ListContactMemories implements GET /api/v1/contacts/{id}/memories (spec 0064).
func (s *Server) ListContactMemories(ctx context.Context, req ListContactMemoriesRequestObject) (ListContactMemoriesResponseObject, error) {
	ms, err := s.uc.ListMemories(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListContactMemories200JSONResponse{Items: make([]ContactMemory, len(ms))}
	for i, m := range ms {
		out.Items[i] = toMemory(m)
	}
	return out, nil
}

// CreateContactMemory implements POST /api/v1/contacts/{id}/memories.
func (s *Server) CreateContactMemory(ctx context.Context, req CreateContactMemoryRequestObject) (CreateContactMemoryResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	m, err := s.uc.CreateMemory(ctx, req.Id, req.Body.Text)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return CreateContactMemory201JSONResponse(toMemory(m)), nil
}

// UpdateContactMemory implements PATCH /api/v1/contacts/{id}/memories/{memory_id}.
func (s *Server) UpdateContactMemory(ctx context.Context, req UpdateContactMemoryRequestObject) (UpdateContactMemoryResponseObject, error) {
	if req.Body == nil {
		return nil, badBody()
	}
	m, err := s.uc.UpdateMemory(ctx, req.Id, req.MemoryId, req.Body.Version, req.Body.Text)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return UpdateContactMemory200JSONResponse(toMemory(m)), nil
}

// DeleteContactMemory implements DELETE /api/v1/contacts/{id}/memories/{memory_id}.
func (s *Server) DeleteContactMemory(ctx context.Context, req DeleteContactMemoryRequestObject) (DeleteContactMemoryResponseObject, error) {
	if err := s.uc.DeleteMemory(ctx, req.Id, req.MemoryId); err != nil {
		return nil, ToHTTP(err)
	}
	return DeleteContactMemory204Response{}, nil
}

// ListContactHistory implements GET /api/v1/contacts/{id}/history.
func (s *Server) ListContactHistory(ctx context.Context, req ListContactHistoryRequestObject) (ListContactHistoryResponseObject, error) {
	page, err := s.uc.History(ctx, req.Id, deref(req.Params.Cursor))
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListContactHistory200JSONResponse{Items: make([]ContactEvent, len(page.Items))}
	for i, e := range page.Items {
		ev := ContactEvent{Id: e.ID, Kind: ContactEventKind(e.Kind), CreatedAt: e.CreatedAt}
		if len(e.Fields) > 0 {
			f := e.Fields
			ev.Fields = &f
		}
		if e.ActorID != nil {
			ev.Actor = &UserRef{UserId: *e.ActorID, DisplayName: e.ActorName}
		}
		if e.OtherContactID != nil {
			ev.OtherContact = &ContactRef{Id: *e.OtherContactID, Name: e.OtherName}
		}
		ev.MergeId = e.MergeID
		out.Items[i] = ev
	}
	if page.NextCursor != "" {
		out.NextCursor = &page.NextCursor
	}
	return out, nil
}

func toPick(p domain.Pick) MergePick {
	if p == domain.PickOther {
		return Other
	}
	return Kept
}

func fromPick(p MergePick) domain.Pick {
	if p == Other {
		return domain.PickOther
	}
	if p == Kept {
		return domain.PickKept
	}
	return ""
}

func toSide(m app.MergeSide) MergeSide {
	return MergeSide{Contact: toContact(m.Contact), Conversations: m.Conversations, Notes: m.Notes}
}

// PreviewContactMerge implements GET /api/v1/contacts/{id}/merge-preview.
func (s *Server) PreviewContactMerge(ctx context.Context, req PreviewContactMergeRequestObject) (PreviewContactMergeResponseObject, error) {
	p, err := s.uc.PreviewMerge(ctx, req.Id, req.Params.Other)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := PreviewContactMerge200JSONResponse{
		Kept: toSide(p.Kept), Other: toSide(p.Other), SuggestedKeptId: p.SuggestedKeptID,
		Picks:           MergePicks{Name: toPick(p.Picks.Name), Email: toPick(p.Picks.Email), Phone: toPick(p.Picks.Phone)},
		ConflictInboxes: make([]InboxRef, len(p.ConflictInboxes)),
	}
	for i, in := range p.ConflictInboxes {
		out.ConflictInboxes[i] = InboxRef{Id: in.ID, Name: in.Name}
	}
	return out, nil
}

// MergeContacts implements POST /api/v1/contacts/{id}/merge.
func (s *Server) MergeContacts(ctx context.Context, req MergeContactsRequestObject) (MergeContactsResponseObject, error) {
	b := req.Body
	if b == nil {
		return nil, badBody()
	}
	v, err := s.uc.Merge(ctx, req.Id, app.MergeInput{
		OtherID: b.OtherId, KeptVersion: b.KeptVersion, OtherVersion: b.OtherVersion,
		Picks: domain.MergePicks{Name: fromPick(b.Picks.Name), Email: fromPick(b.Picks.Email), Phone: fromPick(b.Picks.Phone)},
	})
	if err != nil {
		return nil, ToHTTP(err)
	}
	return MergeContacts200JSONResponse{Body: toContact(v), Headers: MergeContacts200ResponseHeaders{ETag: etag(v.Version)}}, nil
}

// ListContactMerges implements GET /api/v1/contacts/{id}/merges.
func (s *Server) ListContactMerges(ctx context.Context, req ListContactMergesRequestObject) (ListContactMergesResponseObject, error) {
	ms, err := s.uc.Merges(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListContactMerges200JSONResponse{Items: make([]ContactMerge, len(ms))}
	for i, m := range ms {
		out.Items[i] = ContactMerge{
			Id: m.ID, MergedId: m.MergedID, MergedName: m.MergedName, CreatedAt: m.CreatedAt, UndoUntil: m.UndoUntil,
			Automatic: m.Automatic,
		}
		if m.ActorID != nil {
			out.Items[i].Actor = &UserRef{UserId: *m.ActorID, DisplayName: m.ActorName}
		}
	}
	return out, nil
}

// UndoContactMerge implements POST /api/v1/contacts/{id}/merges/{merge_id}/undo.
func (s *Server) UndoContactMerge(ctx context.Context, req UndoContactMergeRequestObject) (UndoContactMergeResponseObject, error) {
	r, err := s.uc.UndoMerge(ctx, req.Id, req.MergeId)
	if err != nil {
		return nil, ToHTTP(err)
	}
	cleared := r.ClearedFields
	if cleared == nil {
		cleared = []string{}
	}
	return UndoContactMerge200JSONResponse{Kept: toContact(r.Kept), Restored: toContact(r.Restored), ClearedFields: cleared}, nil
}

// ListContactDuplicates implements GET /api/v1/contacts/duplicates (spec 0065).
func (s *Server) ListContactDuplicates(ctx context.Context, req ListContactDuplicatesRequestObject) (ListContactDuplicatesResponseObject, error) {
	cursor := ""
	if req.Params.Cursor != nil {
		cursor = *req.Params.Cursor
	}
	p, err := s.uc.ListDuplicates(ctx, cursor)
	if err != nil {
		return nil, ToHTTP(err)
	}
	out := ListContactDuplicates200JSONResponse{Items: toDuplicates(p.Items), Total: p.Total}
	if p.NextCursor != "" {
		out.NextCursor = &p.NextCursor
	}
	return out, nil
}

// ListDuplicatesOfContact implements GET /api/v1/contacts/{id}/duplicates (spec 0065).
func (s *Server) ListDuplicatesOfContact(ctx context.Context, req ListDuplicatesOfContactRequestObject) (ListDuplicatesOfContactResponseObject, error) {
	ds, err := s.uc.ContactDuplicates(ctx, req.Id)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return ListDuplicatesOfContact200JSONResponse{Items: toDuplicates(ds)}, nil
}

// DismissContactDuplicate implements POST /api/v1/contacts/duplicates/{duplicate_id}/dismiss.
func (s *Server) DismissContactDuplicate(ctx context.Context, req DismissContactDuplicateRequestObject) (DismissContactDuplicateResponseObject, error) {
	if err := s.uc.DismissDuplicate(ctx, req.DuplicateId); err != nil {
		return nil, ToHTTP(err)
	}
	return DismissContactDuplicate204Response{}, nil
}

// GetContactSettings implements GET /api/v1/contacts/settings (spec 0065).
func (s *Server) GetContactSettings(ctx context.Context, _ GetContactSettingsRequestObject) (GetContactSettingsResponseObject, error) {
	st, err := s.uc.Settings(ctx)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return GetContactSettings200JSONResponse{AutoMerge: st.AutoMerge, Version: st.Version}, nil
}

// PutContactSettings implements PUT /api/v1/contacts/settings (spec 0065).
func (s *Server) PutContactSettings(ctx context.Context, req PutContactSettingsRequestObject) (PutContactSettingsResponseObject, error) {
	if req.Body == nil {
		return nil, httpx.NewError(http.StatusUnprocessableEntity, httpx.CodeValidationFailed, "A body is required.")
	}
	st, err := s.uc.SaveSettings(ctx, req.Body.AutoMerge, req.Body.Version)
	if err != nil {
		return nil, ToHTTP(err)
	}
	return PutContactSettings200JSONResponse{AutoMerge: st.AutoMerge, Version: st.Version}, nil
}

func toDuplicates(ds []app.DuplicateView) []ContactDuplicate {
	out := make([]ContactDuplicate, len(ds))
	for i, d := range ds {
		cs := make([]DuplicateContact, 2)
		for j, c := range d.Contacts {
			cs[j] = DuplicateContact{Id: c.ID, Name: c.Name, Email: c.Email, Phone: c.Phone}
		}
		out[i] = ContactDuplicate{
			Id: d.ID, Contacts: cs, Reason: ContactDuplicateReason(d.Reason), Value: d.Value,
			Source: ContactDuplicateSource(d.Source), CreatedAt: d.CreatedAt,
		}
	}
	return out
}
