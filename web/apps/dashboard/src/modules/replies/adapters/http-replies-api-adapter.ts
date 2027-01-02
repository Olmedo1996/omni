import {
  applyMacro,
  createMacro,
  createReply,
  deleteMacro,
  deleteReply,
  getMacro,
  getMySignature,
  listMacros,
  listReplies,
  previewMacro,
  setMySignature,
  updateMacro,
  updateReply,
} from '@omni/api-client';
import type { MacroAction as MacroActionDto } from '@omni/api-client/schemas';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  type ActionProblem,
  type FieldError,
  ForbiddenError,
  InvalidActionError,
  KeyReusedError,
  LimitReachedError,
  MacroChangedError,
  NameTakenError,
  NotApplicableError,
  NotFoundError,
  RateLimitedError,
  ShortcutTakenError,
  UnknownVariableError,
  ValidationError,
  VersionConflictError,
} from '../domain/errors';
import {
  ACTION_TYPES,
  type ActionResult,
  type ActionType,
  type AssignTo,
  type CannedReply,
  type Macro,
  type MacroAction,
  type MacroApplication,
  type MacroFields,
  type MacroPreview,
  PRIORITIES,
  type Priority,
  type ProblemReason,
  type ReplyFields,
  type ReplyOptions,
  type Scope,
  type ScopeFilter,
} from '../domain/reply';
import { SIGN_DEFAULTS, type Signature, type SignDefault } from '../domain/signature';
import type { RepliesApiPort } from '../ports/replies-api-port';

/** What every generated function resolves with (see packages/api-client/custom-fetch.ts). */
interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): v is string => typeof v === 'string';
const num = (v: unknown): v is number => typeof v === 'number';
const bad = (res: Res) => new ApiError(res.status);

const CODES: Record<string, () => Error> = {
  forbidden: () => new ForbiddenError(),
  not_found: () => new NotFoundError(),
  reply_shortcut_taken: () => new ShortcutTakenError(),
  macro_name_taken: () => new NameTakenError(),
  version_conflict: () => new VersionConflictError(),
  unknown_variable: () => new UnknownVariableError(),
  invalid_action: () => new InvalidActionError(),
  reply_limit_reached: () => new LimitReachedError(),
  macro_limit_reached: () => new LimitReachedError(),
  limit_reached: () => new LimitReachedError(),
  macro_changed: () => new MacroChangedError(),
  idempotency_key_reused: () => new KeyReusedError(),
};

function fieldList(res: Res): FieldError[] {
  const errs = isRec(res.data) && Array.isArray(res.data.errors) ? (res.data.errors as unknown[]) : [];
  return errs.flatMap((e) => (isRec(e) && str(e.field) && str(e.code) ? [{ field: e.field, code: e.code }] : []));
}

/** Translates a failed response (problem+json) into a domain error. */
export function toError(res: Res): Error {
  const code = isRec(res.data) && str(res.data.code) ? res.data.code : undefined;
  if (code === 'validation_failed') return new ValidationError(fieldList(res));
  if (code === 'macro_not_applicable') {
    const problems: ActionProblem[] = fieldList(res).flatMap((f) => {
      const index = Number.parseInt(f.field.replace(/^actions\./, ''), 10);
      return Number.isInteger(index) ? [{ index, reason: f.code as ProblemReason }] : [];
    });
    return new NotApplicableError(problems);
  }
  if (code === 'rate_limited') {
    const secs = Number.parseInt(res.headers.get('Retry-After') ?? '', 10);
    return new RateLimitedError(Number.isFinite(secs) && secs > 0 ? secs : 60);
  }
  const known = code ? CODES[code] : undefined;
  if (known) return known();
  if (res.status === 401) return new UnauthenticatedError();
  return new ApiError(res.status);
}

function ensureStatus(res: Res, ok: number): void {
  if (res.status !== ok) throw toError(res);
}

function items(res: Res): unknown[] {
  if (!isRec(res.data) || !Array.isArray(res.data.items)) throw bad(res);
  return res.data.items as unknown[];
}

const scopeOf = (v: unknown): Scope | null => (v === 'shared' || v === 'personal' ? v : null);

function toReply(res: Res, r: unknown = res.data): CannedReply {
  const scope = isRec(r) ? scopeOf(r.scope) : null;
  if (
    !isRec(r) ||
    !scope ||
    !str(r.id) ||
    !str(r.shortcut) ||
    !str(r.title) ||
    !str(r.body) ||
    !num(r.version) ||
    !str(r.updated_at)
  ) {
    throw bad(res);
  }
  return {
    id: r.id,
    scope,
    shortcut: r.shortcut,
    title: r.title,
    body: r.body,
    options: toOptions(r.options),
    version: r.version,
    updatedAt: new Date(r.updated_at),
  };
}

function toOptions(o: unknown): ReplyOptions | null {
  if (!isRec(o) || !Array.isArray(o.items)) return null;
  const items = o.items.flatMap((i: unknown) =>
    isRec(i) && str(i.title) ? [{ title: i.title, description: str(i.description) ? i.description : '' }] : [],
  );
  if (items.length === 0) return null;
  return { items, ...(str(o.list_button) && o.list_button ? { listButton: o.list_button } : {}) };
}

/** Options as the API takes them; empty descriptions are left out. */
function toOptionsDto(o: ReplyOptions | null) {
  if (!o) return {};
  return {
    options: {
      items: o.items.map((i) => ({ title: i.title, ...(i.description ? { description: i.description } : {}) })),
      ...(o.listButton ? { list_button: o.listButton } : {}),
    },
  };
}

function toAction(res: Res, a: unknown): MacroAction {
  if (!isRec(a) || !str(a.type) || !ACTION_TYPES.includes(a.type as ActionType)) throw bad(res);
  const out: MacroAction = { type: a.type as ActionType };
  if (str(a.body)) out.body = a.body;
  if (Array.isArray(a.tags)) out.tags = a.tags.filter(str);
  if (str(a.priority) && PRIORITIES.includes(a.priority as Priority)) out.priority = a.priority as Priority;
  if ('team_id' in a) out.teamId = str(a.team_id) ? a.team_id : null;
  if (a.to === 'me' || a.to === 'user' || a.to === 'nobody') out.to = a.to as AssignTo;
  if ('user_id' in a) out.userId = str(a.user_id) ? a.user_id : null;
  return out;
}

function toMacro(res: Res, m: unknown = res.data): Macro {
  const scope = isRec(m) ? scopeOf(m.scope) : null;
  if (
    !isRec(m) ||
    !scope ||
    !str(m.id) ||
    !str(m.name) ||
    !Array.isArray(m.actions) ||
    !num(m.version) ||
    !str(m.updated_at)
  ) {
    throw bad(res);
  }
  return {
    id: m.id,
    scope,
    name: m.name,
    actions: (m.actions as unknown[]).map((a) => toAction(res, a)),
    version: m.version,
    updatedAt: new Date(m.updated_at),
  };
}

/** Only the fields of the action's type go out, as the contract expects. */
export function toActionDto(a: MacroAction): MacroActionDto {
  switch (a.type) {
    case 'send_message':
    case 'add_note':
      return { type: a.type, body: a.body ?? '' };
    case 'add_tags':
    case 'remove_tags':
      return { type: a.type, tags: a.tags ?? [] };
    case 'set_priority':
      return { type: a.type, priority: a.priority ?? 'none' };
    case 'set_team':
      return { type: a.type, team_id: a.teamId ?? null };
    case 'assign':
      return a.to === 'user'
        ? { type: a.type, to: 'user', user_id: a.userId ?? null }
        : { type: a.type, to: a.to ?? 'me' };
    case 'resolve':
      return { type: a.type };
  }
}

function toPreview(res: Res): MacroPreview {
  const p = res.data;
  if (!isRec(p) || !str(p.macro_id) || !num(p.macro_version) || typeof p.applicable !== 'boolean') throw bad(res);
  if (!Array.isArray(p.actions)) throw bad(res);
  return {
    macroId: p.macro_id,
    macroVersion: p.macro_version,
    applicable: p.applicable,
    actions: (p.actions as unknown[]).map((a) => {
      if (!isRec(a) || !num(a.index)) throw bad(res);
      return {
        index: a.index,
        action: toAction(res, a.action),
        missing: Array.isArray(a.missing_variables) ? a.missing_variables.filter(str) : [],
        problem: str(a.problem) ? (a.problem as ProblemReason) : null,
      };
    }),
  };
}

function toApplication(res: Res): MacroApplication {
  const a = res.data;
  if (!isRec(a) || typeof a.duplicate !== 'boolean' || !Array.isArray(a.results)) throw bad(res);
  return {
    duplicate: a.duplicate,
    results: (a.results as unknown[]).map((r): ActionResult => {
      if (!isRec(r) || !num(r.index) || !str(r.action) || (r.outcome !== 'applied' && r.outcome !== 'unchanged')) {
        throw bad(res);
      }
      return { index: r.index, action: r.action as ActionType, outcome: r.outcome };
    }),
  };
}

/** A signature from the API; anything unexpected is a 500-like failure. */
export function toSignature(res: Res): Signature {
  const d = res.data;
  if (!isRec(d) || !str(d.body) || !SIGN_DEFAULTS.includes(d.default_on as SignDefault)) throw bad(res);
  return { body: d.body, defaultOn: d.default_on as SignDefault };
}

export class HttpRepliesApiAdapter implements RepliesApiPort {
  async getSignature(): Promise<Signature> {
    const res = await getMySignature();
    ensureStatus(res, 200);
    return toSignature(res);
  }

  async saveSignature(s: Signature): Promise<Signature> {
    const res = await setMySignature({ body: s.body, default_on: s.defaultOn });
    ensureStatus(res, 200);
    return toSignature(res);
  }

  async listReplies(filter: { q?: string; scope?: ScopeFilter }): Promise<CannedReply[]> {
    const q = filter.q?.trim();
    const res = await listReplies({ ...(q ? { q } : {}), ...(filter.scope ? { scope: filter.scope } : {}) });
    ensureStatus(res, 200);
    return items(res).map((r) => toReply(res, r));
  }

  async createReply(fields: ReplyFields): Promise<CannedReply> {
    const { options, ...rest } = fields;
    const res = await createReply({ ...rest, ...toOptionsDto(options) });
    ensureStatus(res, 201);
    return toReply(res);
  }

  async updateReply(id: string, version: number, fields: Omit<ReplyFields, 'scope'>): Promise<CannedReply> {
    const res = await updateReply(id, {
      version,
      shortcut: fields.shortcut,
      title: fields.title,
      body: fields.body,
      ...toOptionsDto(fields.options),
    });
    ensureStatus(res, 200);
    return toReply(res);
  }

  async deleteReply(id: string): Promise<void> {
    ensureStatus(await deleteReply(id), 204);
  }

  async listMacros(): Promise<Macro[]> {
    const res = await listMacros();
    ensureStatus(res, 200);
    return items(res).map((m) => toMacro(res, m));
  }

  async getMacro(id: string): Promise<Macro> {
    const res = await getMacro(id);
    ensureStatus(res, 200);
    return toMacro(res);
  }

  async createMacro(fields: MacroFields): Promise<Macro> {
    const res = await createMacro({ scope: fields.scope, name: fields.name, actions: fields.actions.map(toActionDto) });
    ensureStatus(res, 201);
    return toMacro(res);
  }

  async updateMacro(id: string, version: number, fields: Omit<MacroFields, 'scope'>): Promise<Macro> {
    const res = await updateMacro(id, { version, name: fields.name, actions: fields.actions.map(toActionDto) });
    ensureStatus(res, 200);
    return toMacro(res);
  }

  async deleteMacro(id: string): Promise<void> {
    ensureStatus(await deleteMacro(id), 204);
  }

  async previewMacro(conversationId: string, macroId: string): Promise<MacroPreview> {
    const res = await previewMacro(conversationId, macroId);
    ensureStatus(res, 200);
    return toPreview(res);
  }

  async applyMacro(conversationId: string, macroId: string, key: string, version: number): Promise<MacroApplication> {
    const res = await applyMacro(conversationId, macroId, { idempotency_key: key, macro_version: version });
    ensureStatus(res, 200);
    return toApplication(res);
  }
}
