import {
  blockContact,
  createContact,
  createContactNote,
  deleteContact,
  deleteContactNote,
  eraseContact,
  getContact,
  listContactHistory,
  listContactNotes,
  listContacts,
  restoreContact,
  unblockContact,
  updateContact,
  updateContactNote,
} from '@omni/api-client';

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
  Note,
  NotePage,
  PersonRef,
} from '../domain/contact';
import {
  ActiveTenantChangedError,
  ContactDeletedError,
  ContactErasedError,
  DuplicateContactError,
  DuplicateDeletedContactError,
  type FieldError,
  ForbiddenError,
  InvalidCursorError,
  NoActiveTenantError,
  NotFoundError,
  RateLimitedError,
  ValidationError,
  VersionConflictError,
} from '../domain/errors';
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

function toContact(res: Res): Contact {
  const c = res.data;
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
  };
}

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

const KINDS: readonly EventKind[] = [
  'created',
  'updated',
  'blocked',
  'unblocked',
  'deleted',
  'restored',
  'restored_by_message',
  'erased',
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
        };
      }),
    };
  }
}
