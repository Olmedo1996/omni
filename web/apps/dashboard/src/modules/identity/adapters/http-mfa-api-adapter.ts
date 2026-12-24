import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError } from '@/shared/http/api-error';

import {
  InvalidMfaCodeError,
  MfaChallengeExpiredError,
  type MfaFactor,
  MfaRequiredByTenantError,
  type MfaSetup,
  MfaStateChangedError,
  type MfaStatus,
  type TrustedDevice,
} from '../domain/mfa';
import type { MfaApiPort, MfaLoginResult } from '../ports/mfa-api-port';
import { toError, toUser } from './http-identity-api-adapter';

interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}
type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;

function mfaError(res: Res): Error {
  const code = isRec(res.data) ? res.data.code : undefined;
  switch (code) {
    case 'invalid_mfa_code':
      return new InvalidMfaCodeError();
    case 'mfa_challenge_expired':
      return new MfaChallengeExpiredError();
    case 'mfa_required_by_tenant':
      return new MfaRequiredByTenantError();
    case 'mfa_already_enabled':
    case 'mfa_not_pending':
    case 'mfa_not_enabled':
      return new MfaStateChangedError();
  }
  return toError(res);
}

async function call(url: string, body?: unknown, method = 'POST'): Promise<Res> {
  // customFetch keeps these calls out of the initial bundle (ADR-0023).
  if (method === 'DELETE') return customFetch<Res>(url, { method });
  return customFetch<Res>(
    url,
    body === undefined ? {} : { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) },
  );
}

const date = (v: unknown) => new Date(String(v));

function toDevice(d: unknown): TrustedDevice {
  const r = isRec(d) ? d : {};
  return {
    id: String(r.id ?? ''),
    label: String(r.label ?? ''),
    createdAt: date(r.created_at),
    lastUsedAt: r.last_used_at ? date(r.last_used_at) : null,
    expiresAt: date(r.expires_at),
    current: r.current === true,
  };
}

function ok(res: Res, status = 200): Rec {
  if (res.status !== status) throw mfaError(res);
  if (status === 204) return {};
  if (!isRec(res.data)) throw new ApiError(res.status);
  return res.data;
}

function toSetup(d: Rec): MfaSetup {
  return { otpauthUrl: String(d.otpauth_url ?? ''), secret: String(d.secret ?? ''), qrSvg: String(d.qr_svg ?? '') };
}

const codes = (d: Rec) => (Array.isArray(d.backup_codes) ? d.backup_codes.map(String) : []);
const factorBody = (f: MfaFactor) => ('code' in f ? { code: f.code } : { backup_code: f.backupCode });

export class HttpMfaApiAdapter implements MfaApiPort {
  async status(): Promise<MfaStatus> {
    const d = ok(await call('/api/v1/me/mfa'));
    return {
      enabled: d.enabled === true,
      pending: d.pending === true,
      backupCodesLeft: typeof d.backup_codes_left === 'number' ? d.backup_codes_left : 0,
      requiredBy: Array.isArray(d.required_by) ? d.required_by.map(String) : [],
    };
  }

  async start(password: string): Promise<MfaSetup> {
    return toSetup(ok(await call('/api/v1/me/mfa', { password })));
  }

  async verify(code: string): Promise<string[]> {
    return codes(ok(await call('/api/v1/me/mfa/verify', { code })));
  }

  async disable(password: string, factor: MfaFactor): Promise<void> {
    ok(await call('/api/v1/me/mfa/disable', { password, ...factorBody(factor) }), 204);
  }

  async regenerateBackupCodes(code: string): Promise<string[]> {
    return codes(ok(await call('/api/v1/me/mfa/backup-codes', { code })));
  }

  async loginStep(challenge: string, factor: MfaFactor, remember = false): Promise<MfaLoginResult> {
    const body = { challenge, ...factorBody(factor), ...(remember ? { remember_device: true } : {}) };
    const d = ok(await call('/api/v1/auth/login/mfa', body));
    const user = toUser(d.user);
    if (!user) throw new ApiError(200);
    return Array.isArray(d.backup_codes) ? { user, backupCodes: codes(d) } : { user };
  }

  async devices(): Promise<TrustedDevice[]> {
    const d = ok(await call('/api/v1/me/devices'));
    return Array.isArray(d.items) ? d.items.map(toDevice) : [];
  }

  async forgetDevice(id: string): Promise<void> {
    ok(await call(`/api/v1/me/devices/${encodeURIComponent(id)}`, undefined, 'DELETE'), 204);
  }

  async forgetDevices(): Promise<void> {
    ok(await call('/api/v1/me/devices', undefined, 'DELETE'), 204);
  }

  async enrollStart(challenge: string): Promise<MfaSetup> {
    return toSetup(ok(await call('/api/v1/auth/login/mfa/enroll', { challenge })));
  }
}
