import { customFetch } from '@omni/api-client/custom-fetch';

import {
  type CustomRole,
  type CustomRoleInput,
  type GrantablePermission,
  isGrantable,
  type RoleChoice,
} from '../domain/custom-role';
import type { Member } from '../domain/member';
import type { RolesApiPort } from '../ports/roles-api-port';
import { toCustomRef, toError, toMember } from './http-tenancy-api-adapter';

interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;

// The roles page is lazy and admin-only: customFetch keeps these calls out of the initial load
// (ADR-0023).
const call = (method: string, path: string, body?: unknown) =>
  customFetch<Res>(path, {
    method,
    ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
  });

function ensure(res: Res, ok: number): void {
  if (res.status !== ok) throw toError(res);
}

function toRole(d: unknown): CustomRole | null {
  const ref = toCustomRef(d);
  if (!ref || !isRec(d)) return null;
  return {
    ...ref,
    description: typeof d.description === 'string' ? d.description : '',
    permissions: Array.isArray(d.permissions) ? d.permissions.filter(isGrantable) : [],
    members: typeof d.members === 'number' ? d.members : 0,
    version: typeof d.version === 'number' ? d.version : 1,
  };
}

function one(res: Res): CustomRole {
  const r = toRole(res.data);
  if (!r) throw toError({ ...res, status: 502 });
  return r;
}

const body = (input: CustomRoleInput) => ({
  name: input.name,
  description: input.description,
  conversation_scope: input.scope,
  permissions: input.permissions,
});

export class HttpRolesApiAdapter implements RolesApiPort {
  async list(): Promise<{ items: CustomRole[]; grantable: GrantablePermission[] }> {
    const res = await call('GET', '/api/v1/tenant/roles');
    ensure(res, 200);
    const d = isRec(res.data) ? res.data : {};
    return {
      items: (Array.isArray(d.items) ? d.items : []).map(toRole).filter((r): r is CustomRole => r !== null),
      grantable: Array.isArray(d.grantable) ? d.grantable.filter(isGrantable) : [],
    };
  }

  async create(input: CustomRoleInput): Promise<CustomRole> {
    const res = await call('POST', '/api/v1/tenant/roles', body(input));
    ensure(res, 201);
    return one(res);
  }

  async update(id: string, input: CustomRoleInput, version: number): Promise<CustomRole> {
    const res = await call('PATCH', `/api/v1/tenant/roles/${encodeURIComponent(id)}`, { ...body(input), version });
    ensure(res, 200);
    return one(res);
  }

  async remove(id: string, version: number, moveTo: RoleChoice): Promise<void> {
    const to = moveTo.kind === 'fixed' ? moveTo.role : moveTo.id;
    const q = new URLSearchParams({ version: String(version), move_to: to });
    const res = await call('DELETE', `/api/v1/tenant/roles/${encodeURIComponent(id)}?${q}`);
    ensure(res, 204);
  }

  async setMemberRole(userId: string, choice: RoleChoice): Promise<Member> {
    const res = await call(
      'PATCH',
      `/api/v1/tenant/members/${encodeURIComponent(userId)}`,
      choice.kind === 'fixed' ? { role: choice.role } : { custom_role_id: choice.id },
    );
    ensure(res, 200);
    return toMember(res, res.data);
  }
}
