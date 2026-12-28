import {
  blockContact,
  createContact,
  createContactMemory,
  createContactNote,
  deleteContact,
  deleteContactMemory,
  deleteContactNote,
  eraseContact,
  getContact,
  listContactHistory,
  listContactMemories,
  listContactNotes,
  listContacts,
  restoreContact,
  unblockContact,
  updateContact,
  updateContactMemory,
  updateContactNote,
} from '@omni/api-client';
import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import type {
  Contact,
  ContactFields,
  ContactPage,
  ContactQuery,
  ContactSummary,
  EventKind,
  HistoryPage,
  Identity,
  Memory,
  Note,
  NotePage,
  PersonRef,
} from '../domain/contact';
import type {
  ContactDuplicate,
  ContactSettings,
  DuplicateContact,
  DuplicatePage,
  DuplicateReason,
  DuplicateSource,
} from '../domain/duplicate';
import {
  ActiveTenantChangedError,
  ContactDeletedError,
  ContactErasedError,
  ContactMergedError,
  DuplicateClosedError,
  DuplicateContactError,
  DuplicateDeletedContactError,
  type FieldError,
  ForbiddenError,
  InvalidCursorError,
  MergeNotUndoableError,
  MergeOpenConversationError,
  NoActiveTenantError,
  NotFoundError,
  RateLimitedError,
  SameContactError,
  ValidationError,
  VersionConflictError,
} from '../domain/errors';
import type { ContactMerge, MergeInput, MergePick, MergePreview, MergeSide, UndoMergeResult } from '../domain/merge';
import type { ContactsApiPort } from '../ports/contacts-api-port';

/** What every generated function resolves with (see packages/api-client/custom-fetch.ts). */
interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): v is string => typeof v === 'string';
const nullableStr = (v: unknown): string | null => (str(v) ? v : null);

/** Thrown when a 2xx body does not have the shape of the contract. */
const bad = (res: Res) => new ApiError(res.status);

const CODES: Record<string, () => Error> = {
  no_active_tenant: () => new NoActiveTenantError(),
  active_tenant_changed: () => new ActiveTenantChangedError(),
  forbidden: () => new ForbiddenError(),
  not_found: () => new NotFoundError(),
  version_conflict: () => new VersionConflictError(),
  duplicate_deleted_contact: () => new DuplicateDeletedContactError(),
  contact_deleted: () => new ContactDeletedError(),
  contact_erased: () => new ContactErasedError(),
  invalid_cursor: () => new InvalidCursorError(),
  contact_merged: () => new ContactMergedError(),
  same_contact: () => new SameContactError(),
  merge_open_conversation: () => new MergeOpenConversationError(),
  merge_not_undoable: () => new MergeNotUndoableError(),
  duplicate_closed: () => new DuplicateClosedError(),
};

/** Translates a failed response (problem+json) into a domain error. */
export function toError(res: Res): Error {
  const code = isRec(res.data) && str(res.data.code) ? res.data.code : undefined;
  if (code === 'validation_failed') {
    const errs = isRec(res.data) && Array.isArray(res.data.errors) ? (res.data.errors as unknown[]) : [];
    const fields: FieldError[] = errs.flatMap((e) =>
      isRec(e) && str(e.field) && str(e.code) ? [{ field: e.field, code: e.code }] : [],
    );
    return new ValidationError(fields);
  }
  if (code === 'rate_limited') {
    const secs = Number.parseInt(res.headers.get('Retry-After') ?? '', 10);
    return new RateLimitedError(Number.isFinite(secs) && secs > 0 ? secs : 60);
  }
  if (code === 'duplicate_contact') {
    const meta = isRec(res.data) && isRec(res.data.meta) ? res.data.meta : {};
    return new DuplicateContactError(nullableStr(meta.contact_id));
  }
  const known = code ? CODES[code] : undefined;
  if (known) return known();
  if (res.status === 401) return new UnauthenticatedError();
  return new ApiError(res.status);
}

function ensureStatus(res: Res, ok: number): void {
  if (res.status !== ok) throw toError(res);
}

const date = (res: Res, v: unknown): Date => {
  if (!str(v)) throw bad(res);
  return new Date(v);
};

function toPerson(res: Res, p: unknown): PersonRef {
  if (!isRec(p) || !str(p.user_id) || !str(p.display_name)) throw bad(res);
  return { userId: p.user_id, displayName: p.display_name };
}

function toSummary(res: Res, c: unknown): ContactSummary {
  if (!isRec(c) || !str(c.id) || !str(c.created_at)) throw bad(res);
  return {
    id: c.id,
    name: nullableStr(c.name),
    email: nullableStr(c.email),
    phone: nullableStr(c.phone),
    blocked: c.blocked === true,
    deleted: c.deleted === true,
    createdAt: new Date(c.created_at),
  };
}

function toIdentity(res: Res, i: unknown): Identity {
  if (!isRec(i) || !str(i.id) || !str(i.provider) || !str(i.external_id)) throw bad(res);
  return {
    id: i.id,
    provider: i.provider,
    label: str(i.connection_label) ? i.connection_label : '',
    externalId: i.external_id,
    createdAt: date(res, i.created_at),
  };
}

function toContact(res: Res, data: unknown = res.data): Contact {
  const c = data;
  if (!isRec(c) || typeof c.version !== 'number' || !Array.isArray(c.identities)) throw bad(res);
  return {
    ...toSummary(res, c),
    blockedAt: str(c.blocked_at) ? new Date(c.blocked_at) : null,
    blockedBy: c.blocked_by ? toPerson(res, c.blocked_by) : null,
    blockReason: nullableStr(c.block_reason),
    erased: c.erased === true,
    version: c.version,
    identities: (c.identities as unknown[]).map((i) => toIdentity(res, i)),
    updatedAt: date(res, c.updated_at),
    mergedIntoId: nullableStr(c.merged_into_id),
    mergedAt: str(c.merged_at) ? new Date(c.merged_at) : null,
    customAttributes: isRec(c.custom_attributes) && !Array.isArray(c.custom_attributes) ? c.custom_attributes : {},
    marketingConsent:
      c.marketing_consent === 'granted' || c.marketing_consent === 'revoked' ? c.marketing_consent : 'unknown',
  };
}

function toSide(res: Res, s: unknown): MergeSide {
  if (!isRec(s) || typeof s.conversations !== 'number' || typeof s.notes !== 'number') throw bad(res);
  return { contact: toContact(res, s.contact), conversations: s.conversations, notes: s.notes };
}

const pick = (v: unknown): MergePick => (v === 'other' ? 'other' : 'kept');

function page(res: Res): { items: unknown[]; nextCursor: string | null } {
  if (!isRec(res.data) || !Array.isArray(res.data.items)) throw bad(res);
  return { items: res.data.items as unknown[], nextCursor: nullableStr(res.data.next_cursor) };
}

function toNote(res: Res, n: unknown): Note {
  if (!isRec(n) || !str(n.id) || !str(n.body)) throw bad(res);
  return {
    id: n.id,
    body: n.body,
    author: toPerson(res, n.author),
    createdAt: date(res, n.created_at),
    editedAt: str(n.edited_at) ? new Date(n.edited_at) : null,
  };
}

function toMemory(res: Res, m: unknown): Memory {
  if (!isRec(m) || !str(m.id) || !str(m.text) || typeof m.version !== 'number') throw bad(res);
  return {
    id: m.id,
    text: m.text,
    source: m.source === 'person' ? 'person' : 'ai',
    updatedBy: m.updated_by ? toPerson(res, m.updated_by) : null,
    conversationId: nullableStr(m.conversation_id),
    version: m.version,
    createdAt: date(res, m.created_at),
    updatedAt: date(res, m.updated_at),
  };
}

const KINDS: readonly EventKind[] = [
  'created',
  'updated',
  'blocked',
  'unblocked',
  'deleted',
  'restored',
  'restored_by_message',
  'erased',
  'attributes_changed',
  'merged',
  'unmerged',
];

/** Same as the contract: absent fields stay, empty strings clear. Only what the person typed goes out. */
const body = (f: Partial<ContactFields>) => ({
  ...(f.name === undefined ? {} : { name: f.name.trim() }),
  ...(f.email === undefined ? {} : { email: f.email.trim() }),
  ...(f.phone === undefined ? {} : { phone: f.phone.trim() }),
});

/**
 * Implements the port with the client generated by Orval from the OpenAPI contract (ADR-0017).
 * Credentials, X-CSRF-Token and X-Omni-Tenant are added by custom-fetch.ts. Personal data only
 * goes in the bodies and responses: it is not logged or stored here.
 */
export class HttpContactsApiAdapter implements ContactsApiPort {
  async list(query: ContactQuery, cursor: string | null): Promise<ContactPage> {
    const q = query.q.trim();
    const res = await listContacts({
      sort: query.sort,
      ...(q ? { q } : {}),
      ...(query.blocked ? { blocked: true } : {}),
      ...(query.deleted ? { deleted: true } : {}),
      ...(cursor ? { cursor } : {}),
      ...(query.filter ? { filter: query.filter } : {}),
    });
    ensureStatus(res, 200);
    const p = page(res);
    return { items: p.items.map((c) => toSummary(res, c)), nextCursor: p.nextCursor };
  }

  async get(id: string): Promise<Contact> {
    const res = await getContact(id);
    ensureStatus(res, 200);
    return toContact(res);
  }

  async create(fields: Partial<ContactFields>): Promise<Contact> {
    const res = await createContact(body(fields));
    ensureStatus(res, 201);
    return toContact(res);
  }

  async update(id: string, fields: Partial<ContactFields>, version: number): Promise<Contact> {
    const res = await updateContact(id, body(fields), { headers: { 'If-Match': `"${version}"` } });
    ensureStatus(res, 200);
    return toContact(res);
  }

  async block(id: string, reason: string): Promise<Contact> {
    const res = await blockContact(id, reason.trim() ? { reason: reason.trim() } : {});
    ensureStatus(res, 200);
    return toContact(res);
  }

  async unblock(id: string): Promise<Contact> {
    const res = await unblockContact(id);
    ensureStatus(res, 200);
    return toContact(res);
  }

  async delete(id: string): Promise<void> {
    ensureStatus(await deleteContact(id), 204);
  }

  async restore(id: string): Promise<Contact> {
    const res = await restoreContact(id);
    ensureStatus(res, 200);
    return toContact(res);
  }

  async erase(id: string): Promise<void> {
    ensureStatus(await eraseContact(id, { confirm: true }), 204);
  }

  async listNotes(id: string, cursor: string | null): Promise<NotePage> {
    const res = await listContactNotes(id, cursor ? { cursor } : undefined);
    ensureStatus(res, 200);
    const p = page(res);
    return { items: p.items.map((n) => toNote(res, n)), nextCursor: p.nextCursor };
  }

  async addNote(id: string, text: string): Promise<Note> {
    const res = await createContactNote(id, { body: text });
    ensureStatus(res, 201);
    return toNote(res, res.data);
  }

  async editNote(id: string, noteId: string, text: string): Promise<Note> {
    const res = await updateContactNote(id, noteId, { body: text });
    ensureStatus(res, 200);
    return toNote(res, res.data);
  }

  async deleteNote(id: string, noteId: string): Promise<void> {
    ensureStatus(await deleteContactNote(id, noteId), 204);
  }

  async listMemories(id: string): Promise<Memory[]> {
    const res = await listContactMemories(id);
    ensureStatus(res, 200);
    return page(res).items.map((m) => toMemory(res, m));
  }

  async addMemory(id: string, text: string): Promise<Memory> {
    const res = await createContactMemory(id, { text });
    ensureStatus(res, 201);
    return toMemory(res, res.data);
  }

  async editMemory(id: string, memoryId: string, text: string, version: number): Promise<Memory> {
    const res = await updateContactMemory(id, memoryId, { text, version });
    ensureStatus(res, 200);
    return toMemory(res, res.data);
  }

  async deleteMemory(id: string, memoryId: string): Promise<void> {
    ensureStatus(await deleteContactMemory(id, memoryId), 204);
  }

  async listHistory(id: string, cursor: string | null): Promise<HistoryPage> {
    const res = await listContactHistory(id, cursor ? { cursor } : undefined);
    ensureStatus(res, 200);
    const p = page(res);
    return {
      nextCursor: p.nextCursor,
      items: p.items.map((e) => {
        const kind = isRec(e) ? KINDS.find((k) => k === e.kind) : undefined;
        if (!isRec(e) || !str(e.id) || !kind) throw bad(res);
        return {
          id: e.id,
          kind,
          fields: Array.isArray(e.fields) ? e.fields.filter(str) : [],
          actor: e.actor ? toPerson(res, e.actor) : null,
          createdAt: date(res, e.created_at),
          otherContact:
            isRec(e.other_contact) && str(e.other_contact.id)
              ? { id: e.other_contact.id, name: nullableStr(e.other_contact.name) }
              : null,
          mergeId: nullableStr(e.merge_id),
        };
      }),
    };
  }

  async previewMerge(keptId: string, otherId: string): Promise<MergePreview> {
    // customFetch keeps the merge calls out of the initial bundle (ADR-0023).
    const res = await customFetch<Res>(`/api/v1/contacts/${keptId}/merge-preview?other=${encodeURIComponent(otherId)}`);
    ensureStatus(res, 200);
    const d = res.data;
    if (!isRec(d) || !str(d.suggested_kept_id) || !isRec(d.picks) || !Array.isArray(d.conflict_inboxes)) throw bad(res);
    return {
      kept: toSide(res, d.kept),
      other: toSide(res, d.other),
      suggestedKeptId: d.suggested_kept_id,
      picks: { name: pick(d.picks.name), email: pick(d.picks.email), phone: pick(d.picks.phone) },
      conflictInboxes: (d.conflict_inboxes as unknown[]).map((i) => {
        if (!isRec(i) || !str(i.id) || !str(i.name)) throw bad(res);
        return { id: i.id, name: i.name };
      }),
    };
  }

  async merge(keptId: string, input: MergeInput): Promise<Contact> {
    const res = await customFetch<Res>(`/api/v1/contacts/${keptId}/merge`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        other_id: input.otherId,
        kept_version: input.keptVersion,
        other_version: input.otherVersion,
        picks: input.picks,
      }),
    });
    ensureStatus(res, 200);
    return toContact(res);
  }

  async listMerges(keptId: string): Promise<ContactMerge[]> {
    const res = await customFetch<Res>(`/api/v1/contacts/${keptId}/merges`);
    ensureStatus(res, 200);
    return page(res).items.map((m) => {
      if (!isRec(m) || !str(m.id) || !str(m.merged_id)) throw bad(res);
      return {
        id: m.id,
        mergedId: m.merged_id,
        mergedName: nullableStr(m.merged_name),
        actor: m.actor ? toPerson(res, m.actor) : null,
        automatic: m.automatic === true,
        createdAt: date(res, m.created_at),
        undoUntil: date(res, m.undo_until),
      };
    });
  }

  async undoMerge(keptId: string, mergeId: string): Promise<UndoMergeResult> {
    const res = await customFetch<Res>(`/api/v1/contacts/${keptId}/merges/${mergeId}/undo`, { method: 'POST' });
    ensureStatus(res, 200);
    const d = res.data;
    if (!isRec(d) || !Array.isArray(d.cleared_fields)) throw bad(res);
    return {
      kept: toContact(res, d.kept),
      restored: toContact(res, d.restored),
      clearedFields: (d.cleared_fields as unknown[]).filter(str),
    };
  }

  async listDuplicates(cursor: string | null): Promise<DuplicatePage> {
    const q = cursor ? `?cursor=${encodeURIComponent(cursor)}` : '';
    const res = await customFetch<Res>(`/api/v1/contacts/duplicates${q}`);
    ensureStatus(res, 200);
    const d = res.data;
    if (!isRec(d) || !Array.isArray(d.items) || typeof d.total !== 'number') throw bad(res);
    return {
      items: (d.items as unknown[]).map((x) => toDuplicate(res, x)),
      total: d.total,
      nextCursor: nullableStr(d.next_cursor),
    };
  }

  async contactDuplicates(id: string): Promise<ContactDuplicate[]> {
    const res = await customFetch<Res>(`/api/v1/contacts/${id}/duplicates`);
    ensureStatus(res, 200);
    return page(res).items.map((x) => toDuplicate(res, x));
  }

  async dismissDuplicate(duplicateId: string): Promise<void> {
    const res = await customFetch<Res>(`/api/v1/contacts/duplicates/${duplicateId}/dismiss`, { method: 'POST' });
    ensureStatus(res, 204);
  }

  async getSettings(): Promise<ContactSettings> {
    const res = await customFetch<Res>('/api/v1/contacts/settings');
    ensureStatus(res, 200);
    return toSettings(res);
  }

  async saveSettings(settings: ContactSettings): Promise<ContactSettings> {
    const res = await customFetch<Res>('/api/v1/contacts/settings', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ auto_merge: settings.autoMerge, version: settings.version }),
    });
    ensureStatus(res, 200);
    return toSettings(res);
  }
}

const REASONS: readonly DuplicateReason[] = ['phone', 'email'];
const SOURCES: readonly DuplicateSource[] = ['channel', 'ai', 'widget', 'agent', 'scan'];

function toDuplicate(res: Res, d: unknown): ContactDuplicate {
  if (!isRec(d) || !str(d.id) || !str(d.value) || !Array.isArray(d.contacts) || d.contacts.length !== 2) throw bad(res);
  const reason = REASONS.find((r) => r === d.reason);
  const source = SOURCES.find((x) => x === d.source);
  if (!reason || !source) throw bad(res);
  const side = (c: unknown): DuplicateContact => {
    if (!isRec(c) || !str(c.id)) throw bad(res);
    return { id: c.id, name: nullableStr(c.name), email: nullableStr(c.email), phone: nullableStr(c.phone) };
  };
  const [a, b] = d.contacts as unknown[];
  return { id: d.id, contacts: [side(a), side(b)], reason, value: d.value, source, createdAt: date(res, d.created_at) };
}

function toSettings(res: Res): ContactSettings {
  const d = res.data;
  if (!isRec(d) || typeof d.auto_merge !== 'boolean' || typeof d.version !== 'number') throw bad(res);
  return { autoMerge: d.auto_merge, version: d.version };
}
