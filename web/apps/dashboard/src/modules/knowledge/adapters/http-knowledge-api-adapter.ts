import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  type FieldError,
  ForbiddenError,
  LimitError,
  NotFoundError,
  SlugTakenError,
  UrlTakenError,
  ValidationError,
  VersionConflictError,
} from '../domain/errors';
import {
  type Category,
  FAILURES,
  type Failure,
  type HelpCenter,
  type HelpCenterFields,
  KINDS,
  type Kind,
  type Match,
  type Source,
  type SourceStats,
  STATUSES,
  type Status,
  type WrittenFields,
} from '../domain/knowledge';
import type { KnowledgeApiPort, SourceFilter } from '../ports/knowledge-api-port';

/** What customFetch resolves with (see packages/api-client/custom-fetch.ts). */
interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

// The knowledge screens are lazy: the adapter calls customFetch with the contract's paths
// instead of the generated functions, so it stays in their chunk (ADR-0023).
const call = (path: string, method: string, body?: unknown) =>
  customFetch<Res>(path, {
    method,
    ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
  });

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const num = (v: unknown): number => (typeof v === 'number' ? v : 0);
const strOrNull = (v: unknown): string | null => (typeof v === 'string' && v !== '' ? v : null);
const dateOrNull = (v: unknown): Date | null => (typeof v === 'string' && v !== '' ? new Date(v) : null);
const oneOf = <T extends string>(list: readonly T[], v: unknown, fallback: T): T =>
  (list as readonly unknown[]).includes(v) ? (v as T) : fallback;

// A file goes as multipart/form-data: the browser writes its Content-Type with the boundary.
const send = (path: string, method: string, form: FormData) => customFetch<Res>(path, { method, body: form });

const CODES: Record<string, () => Error> = {
  payload_too_large: () => new ValidationError([{ field: 'file', code: 'too_large' }]),
  version_conflict: () => new VersionConflictError(),
  knowledge_url_taken: () => new UrlTakenError(),
  slug_taken: () => new SlugTakenError(),
  knowledge_limit_reached: () => new LimitError(),
  forbidden: () => new ForbiddenError(),
  not_found: () => new NotFoundError(),
};

function fieldList(res: Res): FieldError[] {
  const errs = isRec(res.data) && Array.isArray(res.data.errors) ? res.data.errors : [];
  return errs.filter(isRec).map((e) => ({ field: str(e.field), code: str(e.code) }));
}

/** Translates a failed response (problem+json) into a domain error. */
export function toError(res: Res): Error {
  const code = isRec(res.data) && typeof res.data.code === 'string' ? res.data.code : undefined;
  if (code === 'validation_failed') return new ValidationError(fieldList(res));
  const known = code ? CODES[code] : undefined;
  if (known) return known();
  if (res.status === 401) return new UnauthenticatedError();
  if (res.status === 403) return new ForbiddenError();
  if (res.status === 404) return new NotFoundError();
  return new ApiError(res.status);
}

async function ok(p: Promise<Res>, status = 200): Promise<Res> {
  const res = await p;
  if (res.status !== status) throw toError(res);
  return res;
}

export function toSource(s: unknown): Source {
  const r = isRec(s) ? s : {};
  return {
    id: str(r.id),
    kind: oneOf<Kind>(KINDS, r.kind, 'article'),
    title: str(r.title),
    body: str(r.body),
    url: strOrNull(r.url),
    fileName: strOrNull(r.file_name),
    status: oneOf<Status>(STATUSES, r.status, 'draft'),
    failure: r.failure === undefined || r.failure === null ? null : oneOf<Failure>(FAILURES, r.failure, 'unavailable'),
    fetchedAt: dateOrNull(r.fetched_at),
    version: num(r.version),
    chunks: num(r.chunks),
    embedded: num(r.embedded),
    updatedAt: new Date(str(r.updated_at)),
    public: r.public === true,
    categoryId: strOrNull(r.category_id),
    slug: strOrNull(r.slug),
  };
}

export function toHelpCenter(h: unknown): HelpCenter {
  const r = isRec(h) ? h : {};
  return {
    stored: r.stored === true,
    enabled: r.enabled === true,
    slug: str(r.slug),
    name: str(r.name),
    welcome: str(r.welcome),
    color: str(r.color) || '#2563eb',
    websiteUrl: str(r.website_url),
    chatInboxId: strOrNull(r.chat_inbox_id),
    noindex: r.noindex === true,
    hasLogo: r.has_logo === true,
    version: num(r.version),
  };
}

export function toCategory(c: unknown): Category {
  const r = isRec(c) ? c : {};
  return {
    id: str(r.id),
    name: str(r.name),
    slug: str(r.slug),
    description: str(r.description),
    position: num(r.position),
    version: num(r.version),
    sources: num(r.sources),
  };
}

function toMatch(m: unknown): Match {
  const r = isRec(m) ? m : {};
  return {
    sourceId: str(r.source_id),
    kind: oneOf<Kind>(KINDS, r.kind, 'article'),
    title: str(r.title),
    url: strOrNull(r.url),
    content: str(r.content),
    by: oneOf(['semantic', 'text', 'both'] as const, r.by, 'text'),
  };
}

const items = (d: unknown): unknown[] => (isRec(d) && Array.isArray(d.items) ? d.items : []);

export class HttpKnowledgeApiAdapter implements KnowledgeApiPort {
  async list(filter: SourceFilter) {
    const q = new URLSearchParams();
    if (filter.kind) q.set('kind', filter.kind);
    if (filter.status) q.set('status', filter.status);
    if (filter.query?.trim()) q.set('q', filter.query.trim());
    if (filter.categoryId) q.set('category_id', filter.categoryId);
    const qs = q.toString();
    const d = (await ok(call(`/api/v1/knowledge/sources${qs ? `?${qs}` : ''}`, 'GET'))).data;
    return { items: items(d).map(toSource), semantic: isRec(d) && d.semantic === true };
  }

  async get(id: string) {
    return toSource((await ok(call(`/api/v1/knowledge/sources/${id}`, 'GET'))).data);
  }

  async createWritten(f: WrittenFields) {
    const body = { kind: f.kind, title: f.title.trim(), body: f.body, publish: f.publish };
    return toSource((await ok(call('/api/v1/knowledge/sources', 'POST', body), 201)).data);
  }

  async addPage(url: string) {
    return toSource((await ok(call('/api/v1/knowledge/sources', 'POST', { kind: 'page', url: url.trim() }), 201)).data);
  }

  async update(id: string, version: number, change: Partial<Omit<WrittenFields, 'kind'>>) {
    const body: Rec = { version };
    if (change.title !== undefined) body.title = change.title.trim();
    if (change.body !== undefined) body.body = change.body;
    if (change.publish !== undefined) body.publish = change.publish;
    return toSource((await ok(call(`/api/v1/knowledge/sources/${id}`, 'PATCH', body))).data);
  }

  async remove(id: string) {
    await ok(call(`/api/v1/knowledge/sources/${id}`, 'DELETE'), 204);
  }

  async refresh(id: string) {
    return toSource((await ok(call(`/api/v1/knowledge/sources/${id}/refresh`, 'POST'), 202)).data);
  }

  async uploadPdf(file: File, title: string, publish: boolean) {
    const form = new FormData();
    form.append('file', file);
    if (title.trim()) form.append('title', title.trim());
    form.append('publish', publish ? 'true' : 'false');
    return toSource((await ok(send('/api/v1/knowledge/sources/pdf', 'POST', form), 201)).data);
  }

  async replacePdf(id: string, version: number, file: File) {
    const form = new FormData();
    form.append('file', file);
    form.append('version', String(version));
    return toSource((await ok(send(`/api/v1/knowledge/sources/${id}/pdf`, 'PUT', form))).data);
  }

  async search(query: string) {
    const q = new URLSearchParams({ q: query.trim() });
    return items((await ok(call(`/api/v1/knowledge/search?${q}`, 'GET'))).data).map(toMatch);
  }

  async place(id: string, version: number, change: { public?: boolean; categoryId?: string | null; slug?: string }) {
    const body: Rec = { version };
    if (change.public !== undefined) body.public = change.public;
    if (change.categoryId !== undefined) body.category_id = change.categoryId ?? '';
    if (change.slug !== undefined) body.slug = change.slug.trim();
    return toSource((await ok(call(`/api/v1/knowledge/sources/${id}`, 'PATCH', body))).data);
  }

  async stats(id: string): Promise<SourceStats> {
    const d = (await ok(call(`/api/v1/knowledge/sources/${id}/stats`, 'GET'))).data;
    const r = isRec(d) ? d : {};
    return {
      views: num(r.views),
      yes: num(r.yes),
      no: num(r.no),
      helpful: typeof r.helpful === 'number' ? r.helpful : null,
    };
  }

  async helpCenter() {
    return toHelpCenter((await ok(call('/api/v1/help-center', 'GET'))).data);
  }

  async saveHelpCenter(f: HelpCenterFields, version: number) {
    const body: Rec = {
      enabled: f.enabled,
      slug: f.slug.trim().toLowerCase(),
      name: f.name.trim(),
      welcome: f.welcome.trim(),
      color: f.color.trim().toLowerCase(),
      website_url: f.websiteUrl.trim(),
      noindex: f.noindex,
      version,
    };
    if (f.chatInboxId) body.chat_inbox_id = f.chatInboxId;
    return toHelpCenter((await ok(call('/api/v1/help-center', 'PUT', body))).data);
  }

  async uploadLogo(file: File) {
    const form = new FormData();
    form.append('file', file);
    return toHelpCenter((await ok(send('/api/v1/help-center/logo', 'POST', form))).data);
  }

  async removeLogo() {
    return toHelpCenter((await ok(call('/api/v1/help-center/logo', 'DELETE'))).data);
  }

  async categories() {
    return items((await ok(call('/api/v1/knowledge/categories', 'GET'))).data).map(toCategory);
  }

  async createCategory(name: string, description: string) {
    const body = { name: name.trim(), description: description.trim() };
    return toCategory((await ok(call('/api/v1/knowledge/categories', 'POST', body), 201)).data);
  }

  async updateCategory(id: string, version: number, change: { name?: string; slug?: string; description?: string }) {
    const body: Rec = { version };
    if (change.name !== undefined) body.name = change.name.trim();
    if (change.slug !== undefined) body.slug = change.slug.trim();
    if (change.description !== undefined) body.description = change.description.trim();
    return toCategory((await ok(call(`/api/v1/knowledge/categories/${id}`, 'PATCH', body))).data);
  }

  async removeCategory(id: string) {
    await ok(call(`/api/v1/knowledge/categories/${id}`, 'DELETE'), 204);
  }

  async orderCategories(ids: string[]) {
    return items((await ok(call('/api/v1/knowledge/categories/order', 'PUT', { ids }))).data).map(toCategory);
  }
}
