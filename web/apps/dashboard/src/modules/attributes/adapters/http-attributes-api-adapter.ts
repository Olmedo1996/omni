import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  type AttributeChanges,
  type AttributeDefinition,
  type AttributeModel,
  type AttributeType,
  type AttributeValues,
  MODELS,
  type NewAttribute,
  TYPES,
  type ValuesChange,
} from '../domain/attribute';
import {
  AttributeLimitError,
  type FieldError,
  ForbiddenError,
  InvalidFilterError,
  KeyBeingCleanedError,
  KeyTakenError,
  NotFoundError,
  OptionInUseError,
  RateLimitedError,
  ReservedKeyError,
  ValidationError,
  VersionConflictError,
  ViewLimitError,
  ViewNameTakenError,
} from '../domain/errors';
import { decodeFilter, type Filter, type ListType } from '../domain/filter';
import type { SavedView } from '../domain/view';
import type { AttributesApiPort } from '../ports/attributes-api-port';

/** What customFetch resolves with (see packages/api-client/custom-fetch.ts). */
interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

// These screens are lazy: the adapter calls customFetch with the contract's paths instead of the
// generated functions, so it stays in their chunk (ADR-0023).
const call = (path: string, method: string, body?: unknown) =>
  customFetch<Res>(path, {
    method,
    ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
  });

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null && !Array.isArray(d);
const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const num = (v: unknown): number => (typeof v === 'number' ? v : 0);
const oneOf = <T extends string>(list: readonly T[], v: unknown, fallback: T): T =>
  (list as readonly unknown[]).includes(v) ? (v as T) : fallback;

const CODES: Record<string, () => Error> = {
  version_conflict: () => new VersionConflictError(),
  attribute_key_taken: () => new KeyTakenError(),
  reserved_attribute_key: () => new ReservedKeyError(),
  attribute_key_being_cleaned: () => new KeyBeingCleanedError(),
  attribute_limit_reached: () => new AttributeLimitError(),
  view_name_taken: () => new ViewNameTakenError(),
  view_limit_reached: () => new ViewLimitError(),
  forbidden: () => new ForbiddenError(),
  not_found: () => new NotFoundError(),
};

function fieldList(res: Res): FieldError[] {
  const errs = isRec(res.data) && Array.isArray(res.data.errors) ? res.data.errors : [];
  return errs.filter(isRec).map((e) => ({ field: str(e.field), code: str(e.code) }));
}

/** Translates a failed response (problem+json) into a domain error. */
export function toError(res: Res): Error {
  const d = isRec(res.data) ? res.data : {};
  const code = typeof d.code === 'string' ? d.code : undefined;
  if (code === 'invalid_filter') {
    const f = fieldList(res)[0];
    const index = Number.parseInt(/conditions\.(\d+)/.exec(f?.field ?? '')?.[1] ?? '', 10);
    return new InvalidFilterError(Number.isFinite(index) ? index : -1, f?.code ?? '');
  }
  if (code === 'attribute_option_in_use') {
    const meta = isRec(d.meta) ? d.meta : {};
    return new OptionInUseError(Number.parseInt(str(meta.count), 10) || 0);
  }
  if (res.status === 422) return new ValidationError(fieldList(res));
  if (code === 'rate_limited' || res.status === 429) {
    const secs = Number.parseInt(res.headers.get('Retry-After') ?? '', 10);
    return new RateLimitedError(Number.isFinite(secs) && secs > 0 ? secs : 60);
  }
  const known = code ? CODES[code] : undefined;
  if (known) return known();
  if (res.status === 401) return new UnauthenticatedError();
  if (res.status === 403) return new ForbiddenError();
  if (res.status === 404) return new NotFoundError();
  return new ApiError(res.status);
}

function ensure(res: Res, ok: number): void {
  if (res.status !== ok) throw toError(res);
}

export function toDefinition(res: Res, d: unknown): AttributeDefinition {
  if (!isRec(d) || typeof d.id !== 'string' || typeof d.key !== 'string') throw new ApiError(res.status);
  return {
    id: d.id,
    model: oneOf<AttributeModel>(MODELS, d.model, 'contact'),
    key: d.key,
    name: str(d.name),
    type: oneOf<AttributeType>(TYPES, d.type, 'text'),
    description: str(d.description),
    options: Array.isArray(d.options)
      ? d.options.filter(isRec).map((o) => ({ id: str(o.id), label: str(o.label) }))
      : [],
    requiredToResolve: d.required_to_resolve === true,
    resolveInboxIds: Array.isArray(d.resolve_inbox_ids)
      ? d.resolve_inbox_ids.filter((x): x is string => typeof x === 'string')
      : [],
    version: num(d.version),
  };
}

export function toView(res: Res, d: unknown): SavedView {
  if (!isRec(d) || typeof d.id !== 'string') throw new ApiError(res.status);
  return {
    id: d.id,
    type: d.type === 'contact' ? 'contact' : 'conversation',
    name: str(d.name),
    filter: decodeFilter(JSON.stringify(d.filter ?? null)) ?? { conditions: [] },
    shared: d.shared === true,
  };
}

const items = (res: Res): unknown[] => {
  const d = res.data;
  if (!isRec(d) || !Array.isArray(d.items)) throw new ApiError(res.status);
  return d.items;
};

export class HttpAttributesApiAdapter implements AttributesApiPort {
  async listDefinitions(model: AttributeModel): Promise<AttributeDefinition[]> {
    const res = await call(`/api/v1/attributes?model=${model}`, 'GET');
    ensure(res, 200);
    return items(res).map((d) => toDefinition(res, d));
  }

  async createDefinition(f: NewAttribute): Promise<AttributeDefinition> {
    const res = await call('/api/v1/attributes', 'POST', {
      model: f.model,
      key: f.key,
      name: f.name,
      type: f.type,
      description: f.description,
      ...(f.type === 'list' ? { options: f.options } : {}),
      ...(f.model === 'conversation'
        ? { required_to_resolve: f.requiredToResolve, resolve_inbox_ids: f.requiredToResolve ? f.resolveInboxIds : [] }
        : {}),
    });
    ensure(res, 201);
    return toDefinition(res, res.data);
  }

  async updateDefinition(id: string, version: number, c: AttributeChanges): Promise<AttributeDefinition> {
    const res = await call(`/api/v1/attributes/${encodeURIComponent(id)}`, 'PATCH', {
      version,
      name: c.name,
      description: c.description,
      options: c.options.map((o) => (o.id ? { id: o.id, label: o.label } : { label: o.label })),
      required_to_resolve: c.requiredToResolve,
      resolve_inbox_ids: c.requiredToResolve ? c.resolveInboxIds : [],
    });
    ensure(res, 200);
    return toDefinition(res, res.data);
  }

  async deleteDefinition(id: string): Promise<void> {
    const res = await call(`/api/v1/attributes/${encodeURIComponent(id)}`, 'DELETE');
    ensure(res, 204);
  }

  async usage(id: string): Promise<number> {
    const res = await call(`/api/v1/attributes/${encodeURIComponent(id)}/usage`, 'GET');
    ensure(res, 200);
    return isRec(res.data) ? num(res.data.count) : 0;
  }

  async setValues(model: AttributeModel, id: string, change: ValuesChange): Promise<AttributeValues> {
    const base = model === 'contact' ? '/api/v1/contacts' : '/api/v1/conversations';
    const res = await call(`${base}/${encodeURIComponent(id)}/attributes`, 'PATCH', change);
    ensure(res, 200);
    const d = res.data;
    return isRec(d) && isRec(d.custom_attributes) ? d.custom_attributes : {};
  }

  async listViews(type: ListType): Promise<SavedView[]> {
    const res = await call(`/api/v1/views?type=${type}`, 'GET');
    ensure(res, 200);
    return items(res).map((d) => toView(res, d));
  }

  async createView(type: ListType, name: string, filter: Filter, shared: boolean): Promise<SavedView> {
    const res = await call('/api/v1/views', 'POST', { type, name, filter, shared });
    ensure(res, 201);
    return toView(res, res.data);
  }

  async updateView(id: string, changes: { name?: string; filter?: Filter }): Promise<SavedView> {
    const res = await call(`/api/v1/views/${encodeURIComponent(id)}`, 'PATCH', changes);
    ensure(res, 200);
    return toView(res, res.data);
  }

  async deleteView(id: string): Promise<void> {
    const res = await call(`/api/v1/views/${encodeURIComponent(id)}`, 'DELETE');
    ensure(res, 204);
  }
}
