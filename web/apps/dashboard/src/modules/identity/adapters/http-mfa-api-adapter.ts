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
import {
  LastFactorError,
  type Passkey,
  type PasskeyCeremony,
  type PasskeyCredential,
  PasskeyInvalidError,
  UserVerificationRequiredError,
} from '../domain/passkey';
import type { User } from '../domain/user';
import type { MfaApiPort, MfaLoginResult } from '../ports/mfa-api-port';
import { createPasskey, getPasskey } from './browser-passkeys';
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
    case 'passkey_invalid':
      return new PasskeyInvalidError();
    case 'user_verification_required':
      return new UserVerificationRequiredError();
    case 'last_factor':
      return new LastFactorError();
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

function toPasskey(d: unknown): Passkey {
  const r = isRec(d) ? d : {};
  return {
    id: String(r.id ?? ''),
    name: String(r.name ?? ''),
    createdAt: date(r.created_at),
    lastUsedAt: r.last_used_at ? date(r.last_used_at) : null,
    synced: r.synced === true,
  };
}

function toCeremony(d: Rec): PasskeyCeremony {
  return { token: String(d.token ?? ''), options: isRec(d.options) ? d.options : {} };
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
const factorBody = (f: MfaFactor) =>
  'code' in f ? { code: f.code } : 'backupCode' in f ? { backup_code: f.backupCode } : { passkey: f.passkey };

export class HttpMfaApiAdapter implements MfaApiPort {
  async status(): Promise<MfaStatus> {
    const d = ok(await call('/api/v1/me/mfa'));
    return {
      enabled: d.enabled === true,
      pending: d.pending === true,
      backupCodesLeft: typeof d.backup_codes_left === 'number' ? d.backup_codes_left : 0,
      passkeys: typeof d.passkeys === 'number' ? d.passkeys : 0,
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

  async passkeys(): Promise<Passkey[]> {
    const d = ok(await call('/api/v1/me/passkeys'));
    return Array.isArray(d.items) ? d.items.map(toPasskey) : [];
  }

  async addPasskey(password: string, name?: string): Promise<Passkey> {
    const c = toCeremony(ok(await call('/api/v1/me/passkeys/options', { password })));
    const credential = await createPasskey(c.options);
    return toPasskey(
      ok(await call('/api/v1/me/passkeys', { token: c.token, credential, ...(name ? { name } : {}) }), 201),
    );
  }

  async renamePasskey(id: string, name: string): Promise<Passkey> {
    return toPasskey(ok(await call(`/api/v1/me/passkeys/${encodeURIComponent(id)}`, { name }, 'PATCH')));
  }

  async removePasskey(id: string, password: string): Promise<void> {
    ok(await call(`/api/v1/me/passkeys/${encodeURIComponent(id)}/remove`, { password }), 204);
  }

  /** A ceremony of the server answered by the browser. */
  private async answer(challenge?: string): Promise<{ token: string; credential: PasskeyCredential }> {
    const c = toCeremony(ok(await call('/api/v1/auth/passkey/options', challenge ? { challenge } : {})));
    return { token: c.token, credential: await getPasskey(c.options) };
  }

  async loginWithPasskey(): Promise<User> {
    const user = toUser(ok(await call('/api/v1/auth/passkey', await this.answer())));
    if (!user) throw new ApiError(200);
    return user;
  }

  async passkeyFactor(challenge: string): Promise<MfaFactor> {
    return { passkey: await this.answer(challenge) };
  }
}
