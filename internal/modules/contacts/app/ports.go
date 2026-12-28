// Package app holds the contact use cases (spec 0007). It knows no infrastructure:
// repositories, the other modules, rate limits and transactions are ports implemented in
// adapters/ and wired in module.go.
package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
	"github.com/Olmedo1996/omni/internal/platform/listfilter"
)

// Perm is a permission of this module. The adapter maps it to the one of tenancy.
type Perm int

// The permissions of spec 0007 §3.
const (
	PermRead     Perm = iota // contacts.read
	PermWrite                // contacts.write
	PermBlock                // contacts.block
	PermDelete               // contacts.delete
	PermErase                // contacts.erase
	PermMerge                // contacts.merge (spec 0037)
	PermSettings             // tenant.update: the contact settings of the company (spec 0065)
)

// Actor is the person of the request in their active company. CanSeeDeleted is true when
// the role has contacts.delete: deleted contacts and their notes exist for them.
type Actor struct {
	TenantID      uuid.UUID
	UserID        uuid.UUID
	CanSeeDeleted bool
}

// Authorizer checks the permission of the request. Its errors are returned as they come.
type Authorizer interface {
	Authorize(ctx context.Context, p Perm) (Actor, error)
}

// TxRunner opens the transaction of the company of ctx (*tx.Runner).
type TxRunner interface {
	WithTenant(ctx context.Context, fn func(ctx context.Context) error) error
}

// User is a person as shown next to a note, an event or a block.
type User struct{ DisplayName string }

// Users is what the module needs from identity: names for authors, in the transaction of ctx.
type Users interface {
	UsersByIDsTx(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]User, error)
}

// ConnectionInfo is what a contact's identity shows about the connection it came from.
type ConnectionInfo struct {
	Provider string
	Label    string
}

// ConnectionLookup tells the provider and a label of channel connections. contacts does
// not import the module that owns them (spec 0008); bootstrap implements this port.
// Connections that are not found (or belong to another company) are absent from the map.
type ConnectionLookup interface {
	Connections(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]ConnectionInfo, error)
}

// RateLimiter spends one event of a policy for a value (the person).
type RateLimiter interface {
	Allow(ctx context.Context, policy, value string) (bool, time.Duration)
}

// Lock is the row lock a read of a contact takes (spec 0007 plan §5). Never read with
// LockShare and then write the same row in the same transaction: take LockUpdate.
type Lock int

const (
	// LockNone is a plain read.
	LockNone Lock = iota
	// LockShare is FOR SHARE: for adding children (notes) that must not race an erase.
	// Never for the public IsBlocked and GetContact: their callers may write next.
	LockShare
	// LockUpdate is FOR NO KEY UPDATE: the contact is going to change. Notes, events and
	// identities can still be added meanwhile.
	LockUpdate
)

// NewContact is a contact to insert. A nil CreatedBy means message ingestion.
type NewContact struct {
	ID                 uuid.UUID
	Name, Email, Phone *string
	CreatedBy          *uuid.UUID
	Now                time.Time
}

// ContactChange replaces name, email and phone (nil clears) of the contact at Version.
type ContactChange struct {
	ID                 uuid.UUID
	Version            int
	Name, Email, Phone *string
	Now                time.Time
}

// NewIdentity is an identity to insert.
type NewIdentity struct {
	ID, ContactID, ConnectionID uuid.UUID
	ExternalID                  string
	Now                         time.Time
}

// NewNote is a note to insert.
type NewNote struct {
	ID, ContactID, AuthorID uuid.UUID
	Body                    string
	Now                     time.Time
}

// NewMemory is a memory to insert (spec 0064).
type NewMemory struct {
	ID, ContactID  uuid.UUID
	Text, Source   string
	UpdatedBy      *uuid.UUID
	ConversationID *uuid.UUID
	Now            time.Time
}

// MemoryRepository keeps the memories of contacts (spec 0064), in the transaction of ctx.
type MemoryRepository interface {
	ListMemories(ctx context.Context, contactID uuid.UUID) ([]domain.Memory, error)
	GetMemory(ctx context.Context, contactID, id uuid.UUID) (domain.Memory, error)
	InsertMemory(ctx context.Context, m NewMemory) (domain.Memory, error)
	// UpdateMemory writes text and source at version; false when the version moved or the
	// memory is gone.
	UpdateMemory(ctx context.Context, contactID, id uuid.UUID, version int32, text, source string, by *uuid.UUID, now time.Time) (domain.Memory, bool, error)
	DeleteMemory(ctx context.Context, contactID, id uuid.UUID) (bool, error)
	// DeleteAIMemory removes one of the AI's memories at version (false: changed or gone).
	DeleteAIMemory(ctx context.Context, contactID, id uuid.UUID, version int32) (bool, error)
	// TrimAIMemories removes the AI's oldest memories until the contact has keep at most.
	TrimAIMemories(ctx context.Context, contactID uuid.UUID, keep int) (int64, error)
	DeleteMemories(ctx context.Context, contactID uuid.UUID) error
}

// NewEvent is a history entry to insert.
type NewEvent struct {
	ID, ContactID uuid.UUID
	domain.Event
	ActorID *uuid.UUID
	Now     time.Time
	// OtherContactID and MergeID: set on merged and unmerged entries (spec 0037).
	OtherContactID, MergeID *uuid.UUID
}

// ListFilter selects a page of contacts. Deleted lists only deleted ones; Blocked, when
// set, only blocked or only not blocked. Search is optional. After is the decoded cursor
// of the previous page (nil for the first) and Limit the rows to read (page size + 1).
type ListFilter struct {
	Deleted bool
	Blocked *bool
	Search  domain.Search
	After   *domain.Cursor
	Limit   int
}

// AdvancedFilter is the filter of spec 0038 ready for the repository: the conditions and the
// types of the custom attributes of contacts.
type AdvancedFilter struct {
	Filter     listfilter.Filter
	Attributes map[string]customattrs.Field
	Now        time.Time
}

// NamedContact is a contact of a list ordered by name, with the sort key PostgreSQL computed
// for it (the lower-cased name; empty when it has none): the cursor of the next page.
type NamedContact struct {
	domain.Contact
	SortKey string
}

// PageAfter is where a page of notes or history continues: the last row of the previous one.
type PageAfter struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

// Repository is the persistence of contacts. Every method runs in the transaction of ctx
// (tx.WithTenant) and for the company of ctx; without a transaction it returns tx.ErrNoTx.
// "No row" is domain.ErrNotFound, or false where the method says so.
type Repository interface {
	InsertContact(ctx context.Context, n NewContact) (c domain.Contact, inserted bool, err error)
	GetContact(ctx context.Context, id uuid.UUID, lock Lock) (domain.Contact, error)
	// FindByPhone and FindByEmail include deleted contacts and lock the row (LockUpdate).
	FindByPhone(ctx context.Context, phone string) (domain.Contact, error)
	FindByEmail(ctx context.Context, email string) (domain.Contact, error)
	// LookupByEmail and LookupByPhone read the contact that has the value, deleted or not,
	// without locking it: to say who holds a duplicate without waiting for (or deadlocking
	// with) another transaction.
	LookupByEmail(ctx context.Context, email string) (domain.Contact, error)
	LookupByPhone(ctx context.Context, phone string) (domain.Contact, error)
	// UpdateContact is domain.ErrVersionConflict if the version moved or the contact is
	// deleted, and ErrDuplicateEmail/ErrDuplicatePhone if the value is taken: run it in a
	// Savepoint, the transaction is aborted by the violation otherwise.
	UpdateContact(ctx context.Context, c ContactChange) (domain.Contact, error)
	SetNameIfEmpty(ctx context.Context, id uuid.UUID, name string, now time.Time) error

	// The state changes return false when the row was not in the state they need.
	Block(ctx context.Context, id, by uuid.UUID, reason *string, now time.Time) (domain.Contact, bool, error)
	// SetConsent changes the marketing consent (spec 0059); false when it already had status.
	SetConsent(ctx context.Context, id uuid.UUID, status string, now time.Time) (domain.Contact, bool, error)
	InsertConsentEvent(ctx context.Context, e NewConsentEvent) error
	ListConsentEvents(ctx context.Context, contact uuid.UUID) ([]ConsentEvent, error)
	// Audience and CountAudience read the contacts of a filter for a campaign (spec 0059).
	Audience(ctx context.Context, adv *AdvancedFilter, after uuid.UUID, limit int) ([]AudienceContact, error)
	CountAudience(ctx context.Context, adv *AdvancedFilter) (AudienceCounts, error)
	Unblock(ctx context.Context, id uuid.UUID, now time.Time) (domain.Contact, bool, error)
	SoftDelete(ctx context.Context, id, by uuid.UUID, now time.Time) (domain.Contact, bool, error)
	Restore(ctx context.Context, id uuid.UUID, now time.Time) (domain.Contact, bool, error)
	RestoreByMessage(ctx context.Context, id uuid.UUID, now time.Time) (domain.Contact, bool, error)
	Erase(ctx context.Context, id, by uuid.UUID, now time.Time) (domain.Contact, bool, error)

	ListByName(ctx context.Context, f ListFilter) ([]NamedContact, error)
	ListByCreated(ctx context.Context, f ListFilter) ([]domain.Contact, error)

	FindIdentity(ctx context.Context, connectionID uuid.UUID, externalID string) (domain.Identity, error)
	// InsertIdentity is false when the identity already exists. A connection that is not
	// of the company is domain.ErrConnectionNotInTenant.
	InsertIdentity(ctx context.Context, n NewIdentity) (domain.Identity, bool, error)
	ListIdentities(ctx context.Context, contactID uuid.UUID) ([]domain.Identity, error)
	// TouchInbound moves the identity's last_inbound_at forward to at (never back).
	TouchInbound(ctx context.Context, connectionID uuid.UUID, externalID string, at time.Time) error
	// ReplyIdentity is the identity of the contact on the connection it wrote from last
	// (domain.ErrNotFound when it has none).
	ReplyIdentity(ctx context.Context, contactID, connectionID uuid.UUID) (domain.Identity, error)
	DeleteIdentities(ctx context.Context, contactID uuid.UUID) error

	InsertNote(ctx context.Context, n NewNote) (domain.Note, error)
	GetNote(ctx context.Context, contactID, id uuid.UUID) (domain.Note, error)
	ListNotes(ctx context.Context, contactID uuid.UUID, after *PageAfter, limit int) ([]domain.Note, error)
	UpdateNote(ctx context.Context, contactID, id uuid.UUID, body string, now time.Time) (domain.Note, error)
	DeleteNote(ctx context.Context, contactID, id uuid.UUID) (bool, error)
	DeleteNotes(ctx context.Context, contactID uuid.UUID) error

	MemoryRepository
	DuplicateRepository

	InsertEvent(ctx context.Context, n NewEvent) error

	// Spec 0038. SetAttributes merges set into the values of a locked, active contact and
	// removes unset, without touching the version (domain.ErrNotFound when it is deleted).
	SetAttributes(ctx context.Context, id uuid.UUID, set []byte, unset []string, now time.Time) (domain.Contact, error)
	// ReplaceAttributes writes the whole set of values of a locked contact.
	ReplaceAttributes(ctx context.Context, id uuid.UUID, values map[string]any) error
	// CountAttribute and CountAttributeOptions count the contacts of the company with a value
	// for key (one of the option ids); PurgeAttribute removes key from up to limit of them.
	CountAttribute(ctx context.Context, key string) (int64, error)
	// ListByNameFiltered and ListByCreatedFiltered are the two orders of the list with a
	// filter of spec 0038.
	ListByNameFiltered(ctx context.Context, f ListFilter, adv *AdvancedFilter) ([]NamedContact, error)
	ListByCreatedFiltered(ctx context.Context, f ListFilter, adv *AdvancedFilter) ([]domain.Contact, error)
	CountAttributeOptions(ctx context.Context, key string, options []string) (int64, error)
	PurgeAttribute(ctx context.Context, key string, limit int) (int64, error)
	ListEvents(ctx context.Context, contactID uuid.UUID, after *PageAfter, limit int) ([]domain.HistoryEntry, error)

	MergeRepository

	// Savepoint runs fn inside a SAVEPOINT: if fn returns an error everything it did is
	// undone (without any DELETE) and the transaction stays usable; the error is returned.
	Savepoint(ctx context.Context, fn func(ctx context.Context) error) error
}

// ContactValues are the fields and the block a merge or an undo writes on a contact.
type ContactValues struct {
	ID          uuid.UUID
	Version     int
	Name        *string
	Email       *string
	Phone       *string
	BlockedAt   *time.Time
	BlockedBy   *uuid.UUID
	BlockReason *string
	Now         time.Time
}

// NewMerge is a merge to record.
type NewMerge struct {
	ID, KeptID, MergedID uuid.UUID
	// ActorID is nil when omni merges on its own (spec 0065).
	ActorID *uuid.UUID
	Undo    domain.MergeUndo
	Now     time.Time
}

// UndoableMerge is a merge into a contact that can still be undone.
type UndoableMerge struct {
	ID, MergedID uuid.UUID
	ActorID      *uuid.UUID
	Automatic    bool
	CreatedAt    time.Time
}

// MovedIdentity is an identity that went back to its contact on undo.
type MovedIdentity struct{ ID, ConnectionID uuid.UUID }

// MergeRepository is the persistence of merges (spec 0037), in the transaction of ctx.
type MergeRepository interface {
	// MergeAway marks the contact merged into keptID (deleted, no email or phone). false:
	// its version moved or it is deleted.
	MergeAway(ctx context.Context, id uuid.UUID, version int, keptID uuid.UUID, actor *uuid.UUID, now time.Time) (domain.Contact, bool, error)
	// SetMerged writes fields and block on the kept contact. false: version moved or deleted;
	// ErrDuplicateEmail/ErrDuplicatePhone in a savepoint, as UpdateContact.
	SetMerged(ctx context.Context, v ContactValues) (domain.Contact, bool, error)
	// Unmerge brings back a contact merged into keptID. false: it is no longer merged into it.
	Unmerge(ctx context.Context, keptID uuid.UUID, v ContactValues) (domain.Contact, bool, error)
	// HoldsEmail and HoldsPhone report whether a contact other than except has the value.
	HoldsEmail(ctx context.Context, email string, except uuid.UUID) (bool, error)
	HoldsPhone(ctx context.Context, phone string, except uuid.UUID) (bool, error)
	MoveIdentities(ctx context.Context, from, to uuid.UUID) ([]uuid.UUID, error)
	MoveIdentitiesBack(ctx context.Context, ids []uuid.UUID, from, to uuid.UUID) ([]MovedIdentity, error)
	MoveNotes(ctx context.Context, from, to uuid.UUID) ([]uuid.UUID, error)
	MoveNotesBack(ctx context.Context, ids []uuid.UUID, from, to uuid.UUID) error
	CountNotes(ctx context.Context, contactID uuid.UUID) (int, error)
	MoveMemories(ctx context.Context, from, to uuid.UUID) ([]uuid.UUID, error)
	MoveMemoriesBack(ctx context.Context, ids []uuid.UUID, from, to uuid.UUID) error
	InsertMerge(ctx context.Context, m NewMerge) error
	// GetMergeForUpdate locks the merge row.
	GetMergeForUpdate(ctx context.Context, id uuid.UUID) (domain.Merge, error)
	// LatestMergeOf is the newest merge (not undone) of mergedID into another contact.
	LatestMergeOf(ctx context.Context, mergedID uuid.UUID) (domain.Merge, error)
	ListUndoableMerges(ctx context.Context, keptID uuid.UUID, since time.Time) ([]UndoableMerge, error)
	// MarkMergeUndone is false when another undo won or the merge is no longer undoable.
	MarkMergeUndone(ctx context.Context, id, by uuid.UUID, since, now time.Time) (bool, error)
	ForgetMergeUndo(ctx context.Context, contactID uuid.UUID) error
	PurgeMergeUndo(ctx context.Context, before time.Time) (int64, error)
	// TenantIDs lists every company (in a transaction without a company).
	TenantIDs(ctx context.Context) ([]uuid.UUID, error)
}

// MergeConversations is what a merge needs from the conversations module (spec 0037).
// contacts does not import it: bootstrap implements this port. Every method runs in the
// transaction of ctx.
type MergeConversations interface {
	// ActiveInboxConflicts are the inboxes where both contacts have an active conversation.
	ActiveInboxConflicts(ctx context.Context, a, b uuid.UUID) ([]InboxRef, error)
	CountForContact(ctx context.Context, id uuid.UUID) (int, error)
	// MoveAll gives every conversation of from to to and returns their ids.
	MoveAll(ctx context.Context, from, to uuid.UUID) ([]uuid.UUID, error)
	// MoveBack gives the conversations of ids that are still on from back to to.
	MoveBack(ctx context.Context, ids []uuid.UUID, from, to uuid.UUID) error
	// MoveStartedSince gives to to the conversations of from started at or after since in the
	// inboxes fed by the connections.
	MoveStartedSince(ctx context.Context, from, to uuid.UUID, connections []uuid.UUID, since time.Time) error
}

// InboxRef is an inbox named in a merge conflict.
type InboxRef struct {
	ID   uuid.UUID
	Name string
}

// MergeVisitors is what a merge needs from the web widget (spec 0037): its visitor sessions
// point to a contact. bootstrap implements it; nil where there is no web widget.
type MergeVisitors interface {
	MoveAll(ctx context.Context, from, to uuid.UUID) ([]uuid.UUID, error)
	MoveBack(ctx context.Context, ids []uuid.UUID, from, to uuid.UUID) error
}

// NewDuplicate is a pair to note (spec 0065): Low and High in the order of domain.Pair.
type NewDuplicate struct {
	Low, High uuid.UUID
	Reason    domain.DuplicateReason
	Value     string
	Source    domain.DuplicateSource
	// ProvedBy is what proved the value on the contact that could not take it ("" if none).
	ProvedBy string
	Now      time.Time
}

// DuplicateRow is an open pair with the two contacts as the list shows them.
type DuplicateRow struct {
	domain.Duplicate
	LowName, LowEmail, LowPhone    *string
	HighName, HighEmail, HighPhone *string
}

// DuplicateRepository is the persistence of possible duplicates and the contact settings
// (spec 0065), in the transaction of ctx.
type DuplicateRepository interface {
	// InsertDuplicate notes a pair; an open one that exists gains the proof if it had none.
	// found is false when the pair was dismissed or merged; inserted is true for a new pair.
	InsertDuplicate(ctx context.Context, n NewDuplicate) (d domain.Duplicate, found, inserted bool, err error)
	GetDuplicateForUpdate(ctx context.Context, id uuid.UUID) (domain.Duplicate, error)
	GetPairForUpdate(ctx context.Context, low, high uuid.UUID) (domain.Duplicate, error)
	// ListOpenDuplicates lists open pairs of active contacts, newest first; contact narrows
	// them to the pairs of one contact.
	ListOpenDuplicates(ctx context.Context, after *PageAfter, contact *uuid.UUID, limit int) ([]DuplicateRow, error)
	CountOpenDuplicates(ctx context.Context) (int64, error)
	// DecideDuplicate is false when the pair is no longer open.
	DecideDuplicate(ctx context.Context, id uuid.UUID, state domain.DuplicateState, by *uuid.UUID, now time.Time) (domain.Duplicate, bool, error)
	SetPairState(ctx context.Context, low, high uuid.UUID, state domain.DuplicateState, by *uuid.UUID, now time.Time) error
	// DuplicatesOfContact are the pairs of contact other than its pair with kept.
	DuplicatesOfContact(ctx context.Context, contact, kept uuid.UUID) ([]domain.Duplicate, error)
	DeleteDuplicate(ctx context.Context, id uuid.UUID) error
	DeleteDuplicatesOfContact(ctx context.Context, contact uuid.UUID) error
	PurgeDecidedDuplicates(ctx context.Context, before time.Time) (int64, error)
	// ContactSettings are the settings of the company; zero (AutoMerge off, version 0) without a row.
	ContactSettings(ctx context.Context) (domain.Settings, error)
	// SaveContactSettings is false when the version moved.
	SaveContactSettings(ctx context.Context, autoMerge bool, version int, by uuid.UUID, now time.Time) (domain.Settings, bool, error)
	// SetProvedPhone marks phone as proved by `by` when it is the contact's phone, in any form.
	SetProvedPhone(ctx context.Context, id uuid.UUID, phone, by string) error
	SetProvedEmail(ctx context.Context, id uuid.UUID, email, by string) error
	CountAutoMergesSince(ctx context.Context, since time.Time) (int64, error)
}

// AutoMergeEnqueuer queues, in the transaction of ctx, the merge omni makes of a pair.
type AutoMergeEnqueuer interface {
	EnqueueAutoMerge(ctx context.Context, tenant, duplicate uuid.UUID) error
}
