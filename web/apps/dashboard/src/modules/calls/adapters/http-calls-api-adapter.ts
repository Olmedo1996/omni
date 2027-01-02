import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  CALL_REASONS,
  CALL_STATUSES,
  type Call,
  type CallFilter,
  type CallPage,
  type CallPermission,
  type InboxCallSettings,
  type PermissionStatus,
  RECORDING_STATES,
  type RecordingType,
} from '../domain/calls';
import { CallForbiddenError, CallNotFoundError, CallProblemError, CallValidationError } from '../domain/errors';
import type { CallsApiPort } from '../ports/calls-api-port';

interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

// Calls load with their dock, list and settings: customFetch keeps this adapter in their chunk
// (ADR-0023).
const call = (path: string, method: string, body?: unknown) =>
  customFetch<Res>(path, {
    method,
    ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
  });

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null && !Array.isArray(d);
const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const num = (v: unknown): number => (typeof v === 'number' ? v : 0);
const numOrNull = (v: unknown): number | null => (typeof v === 'number' ? v : null);
const strOrNull = (v: unknown): string | null => (typeof v === 'string' && v !== '' ? v : null);
const dateOrNull = (v: unknown): Date | null => (typeof v === 'string' && v ? new Date(v) : null);
const items = (d: unknown): unknown[] => (isRec(d) && Array.isArray(d.items) ? d.items : []);

export function toError(res: Res): Error {
  const d = isRec(res.data) ? res.data : {};
  const code = str(d.code);
  if (code === 'validation_failed') {
    const errs = Array.isArray(d.errors) ? d.errors.filter(isRec) : [];
    return new CallValidationError(errs.map((e) => ({ field: str(e.field), code: str(e.code) })));
  }
  if (res.status === 401) return new UnauthenticatedError();
  if (res.status === 403) return new CallForbiddenError();
  if (res.status === 404) return new CallNotFoundError();
  if (code && (res.status === 409 || res.status === 422 || res.status === 502)) return new CallProblemError(code);
  return new ApiError(res.status);
}

async function ok(p: Promise<Res>, status = 200): Promise<Res> {
  const res = await p;
  if (res.status !== status) throw toError(res);
  return res;
}

export function toCall(v: unknown): Call {
  const r = isRec(v) ? v : {};
  const status = CALL_STATUSES.find((s) => s === r.status) ?? 'failed';
  return {
    id: str(r.id),
    inboxId: str(r.inbox_id),
    inboxName: str(r.inbox_name),
    conversationId: str(r.conversation_id),
    conversationNumber: num(r.conversation_number),
    contactId: str(r.contact_id),
    contactName: str(r.contact_name),
    direction: r.direction === 'outbound' ? 'outbound' : 'inbound',
    status,
    reason: CALL_REASONS.find((x) => x === r.reason) ?? null,
    acceptedBy: strOrNull(r.accepted_by),
    startedBy: strOrNull(r.started_by),
    ringsForMe: r.rings_for_me === true,
    ringingAt: dateOrNull(r.ringing_at) ?? new Date(0),
    answeredAt: dateOrNull(r.answered_at),
    endedAt: dateOrNull(r.ended_at),
    durationSeconds: numOrNull(r.duration_seconds),
    sdpOffer: strOrNull(r.sdp_offer),
    sdpAnswer: strOrNull(r.sdp_answer),
    record: r.record === true,
    recording: RECORDING_STATES.find((x) => x === r.recording) ?? null,
  };
}

const PERMISSION_STATUSES: readonly PermissionStatus[] = ['none', 'requested', 'temporary', 'permanent', 'rejected'];

export function toPermission(v: unknown): CallPermission {
  const r = isRec(v) ? v : {};
  return {
    enabled: r.enabled === true,
    status: PERMISSION_STATUSES.find((s) => s === r.status) ?? 'none',
    expiresAt: dateOrNull(r.expires_at),
    requestedAt: dateOrNull(r.requested_at),
    canRequest: r.can_request === true,
    canCall: r.can_call === true,
  };
}

function toSettings(v: unknown): InboxCallSettings {
  const r = isRec(v) ? v : {};
  return {
    enabled: r.enabled === true,
    missedMessage: str(r.missed_message),
    useInboxHours: r.use_inbox_hours === true,
    callbackPermission: r.callback_permission === true,
    permissionText: str(r.permission_text),
    record: r.record === true,
    transcribe: r.transcribe === true,
    version: num(r.version),
  };
}

export class HttpCallsApiAdapter implements CallsApiPort {
  async live(): Promise<Call[]> {
    return items((await ok(call('/api/v1/calls/live', 'GET'))).data).map(toCall);
  }

  async list(filter: CallFilter, cursor: string): Promise<CallPage> {
    const q = new URLSearchParams();
    if (filter.direction) q.set('direction', filter.direction);
    if (filter.statuses?.length) q.set('status', filter.statuses.join(','));
    if (filter.inboxId) q.set('inbox_id', filter.inboxId);
    if (filter.conversationId) q.set('conversation_id', filter.conversationId);
    if (cursor) q.set('cursor', cursor);
    q.set('limit', '50');
    const res = await ok(call(`/api/v1/calls?${q}`, 'GET'));
    const d = isRec(res.data) ? res.data : {};
    return { items: items(d).map(toCall), nextCursor: strOrNull(d.next_cursor) };
  }

  async get(id: string): Promise<Call> {
    return toCall((await ok(call(`/api/v1/calls/${encodeURIComponent(id)}`, 'GET'))).data);
  }

  async accept(id: string, sdpAnswer: string): Promise<Call> {
    const res = await ok(call(`/api/v1/calls/${encodeURIComponent(id)}/accept`, 'POST', { sdp_answer: sdpAnswer }));
    return toCall(res.data);
  }

  async reject(id: string): Promise<void> {
    await ok(call(`/api/v1/calls/${encodeURIComponent(id)}/reject`, 'POST'), 204);
  }

  async end(id: string): Promise<void> {
    await ok(call(`/api/v1/calls/${encodeURIComponent(id)}/end`, 'POST'), 204);
  }

  async start(conversationId: string, sdpOffer: string): Promise<Call> {
    const res = await ok(
      call(`/api/v1/conversations/${encodeURIComponent(conversationId)}/calls`, 'POST', { sdp_offer: sdpOffer }),
      201,
    );
    return toCall(res.data);
  }

  async saveRecordingPart(id: string, n: number, type: RecordingType, data: Blob): Promise<void> {
    const q = new URLSearchParams({ type });
    const res = await customFetch<Res>(`/api/v1/calls/${encodeURIComponent(id)}/recording/parts/${n}?${q}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/octet-stream' },
      body: data,
    });
    if (res.status !== 204) throw toError(res);
  }

  async finishRecording(id: string): Promise<void> {
    await ok(call(`/api/v1/calls/${encodeURIComponent(id)}/recording/finish`, 'POST'), 202);
  }

  async permission(conversationId: string): Promise<CallPermission> {
    return toPermission(
      (await ok(call(`/api/v1/conversations/${encodeURIComponent(conversationId)}/call-permission`, 'GET'))).data,
    );
  }

  async requestPermission(conversationId: string): Promise<CallPermission> {
    const res = await ok(
      call(`/api/v1/conversations/${encodeURIComponent(conversationId)}/call-permission`, 'POST'),
      202,
    );
    return toPermission(res.data);
  }

  async inboxSettings(inboxId: string): Promise<InboxCallSettings> {
    return toSettings((await ok(call(`/api/v1/inboxes/${encodeURIComponent(inboxId)}/call-settings`, 'GET'))).data);
  }

  async saveInboxSettings(inboxId: string, s: InboxCallSettings): Promise<InboxCallSettings> {
    const res = await ok(
      call(`/api/v1/inboxes/${encodeURIComponent(inboxId)}/call-settings`, 'PUT', {
        enabled: s.enabled,
        missed_message: s.missedMessage,
        use_inbox_hours: s.useInboxHours,
        callback_permission: s.callbackPermission,
        permission_text: s.permissionText,
        record: s.record,
        transcribe: s.transcribe,
        version: s.version,
      }),
    );
    return toSettings(res.data);
  }

  async availability(): Promise<boolean> {
    const res = await ok(call('/api/v1/me/call-availability', 'GET'));
    return isRec(res.data) && res.data.accepts_calls === true;
  }

  async setAvailability(accepts: boolean): Promise<boolean> {
    const res = await ok(call('/api/v1/me/call-availability', 'PUT', { accepts_calls: accepts }));
    return isRec(res.data) && res.data.accepts_calls === true;
  }
}
