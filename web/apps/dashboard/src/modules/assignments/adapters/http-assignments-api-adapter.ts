import { getAssignmentQueue, getMyAvailability, setMyAvailability } from '@omni/api-client';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  type AssignmentQueue,
  type Availability,
  isAvailability,
  isWaitingReason,
  type QueueConversation,
  type QueueMember,
} from '../domain/assignment';
import { QueueNotFoundError } from '../domain/errors';
import type { AssignmentsApiPort } from '../ports/assignments-api-port';

/** What every generated function resolves with (see packages/api-client/custom-fetch.ts). */
interface Res {
  status: number;
  data: unknown;
}

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): v is string => typeof v === 'string';
const num = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v);
const bad = (res: Res) => new ApiError(res.status);

function ensureStatus(res: Res, ok: number): void {
  if (res.status === ok) return;
  if (res.status === 401) throw new UnauthenticatedError();
  if (res.status === 404) throw new QueueNotFoundError();
  throw new ApiError(res.status);
}

function toAvailability(res: Res): Availability {
  const status = isRec(res.data) ? res.data.status : undefined;
  if (!isAvailability(status)) throw bad(res);
  return status;
}

function toConversation(res: Res, c: unknown): QueueConversation {
  if (!isRec(c) || !str(c.id) || !num(c.number) || !str(c.contact_id)) throw bad(res);
  return {
    id: c.id,
    number: c.number,
    contactId: c.contact_id,
    teamId: str(c.team_id) ? c.team_id : null,
    priority: str(c.priority) ? c.priority : 'none',
    waitingSince: str(c.waiting_since) ? new Date(c.waiting_since) : null,
    waitingReason: isWaitingReason(c.waiting_reason) ? c.waiting_reason : null,
  };
}

function toMember(res: Res, m: unknown): QueueMember {
  if (!isRec(m) || !str(m.user_id) || !isAvailability(m.status) || !num(m.active) || !num(m.active_in_inbox)) {
    throw bad(res);
  }
  return {
    userId: m.user_id,
    autoAssign: m.auto_assign === true,
    status: m.status,
    connected: m.connected === true,
    active: m.active,
    activeInInbox: m.active_in_inbox,
  };
}

function toQueue(res: Res): AssignmentQueue {
  const q = res.data;
  if (!isRec(q) || !num(q.waiting) || !Array.isArray(q.items) || !Array.isArray(q.members)) throw bad(res);
  return {
    autoAssign: q.auto_assign === true,
    maxPerAgent: num(q.max_per_agent) ? q.max_per_agent : null,
    waiting: q.waiting,
    items: (q.items as unknown[]).map((c) => toConversation(res, c)),
    members: (q.members as unknown[]).map((m) => toMember(res, m)),
  };
}

/** Implements the port with the client generated from the OpenAPI contract (ADR-0017). */
export class HttpAssignmentsApiAdapter implements AssignmentsApiPort {
  async getMyAvailability(): Promise<Availability> {
    const res = await getMyAvailability();
    ensureStatus(res, 200);
    return toAvailability(res);
  }

  async setMyAvailability(status: Availability): Promise<Availability> {
    const res = await setMyAvailability({ status });
    ensureStatus(res, 200);
    return toAvailability(res);
  }

  async getQueue(inboxId: string): Promise<AssignmentQueue> {
    const res = await getAssignmentQueue(inboxId);
    ensureStatus(res, 200);
    return toQueue(res);
  }
}
