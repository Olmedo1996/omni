// Passkeys (spec 0046): what the screens need, and the JSON form of the WebAuthn ceremonies.
// Pure: the browser calls live in adapters/browser-passkeys.ts.

/** A passkey of the person. */
export interface Passkey {
  id: string;
  name: string;
  createdAt: Date;
  lastUsedAt: Date | null;
  /** Copied to other devices by a password manager or a phone account. */
  synced: boolean;
}

export const MAX_PASSKEY_NAME = 60;

/** A ceremony the server started: the options for the browser and the token to send back. */
export interface PasskeyCeremony {
  token: string;
  options: Record<string, unknown>;
}

/** The browser's answer to a ceremony, as JSON (PublicKeyCredential.toJSON()). */
export type PasskeyCredential = Record<string, unknown>;

/** The passkey did not verify, its ceremony expired, or it is not known here. */
export class PasskeyInvalidError extends Error {
  constructor() {
    super('passkey invalid');
    this.name = 'PasskeyInvalidError';
  }
}

/** The key was not unlocked with a PIN, fingerprint or face. */
export class UserVerificationRequiredError extends Error {
  constructor() {
    super('passkey without user verification');
    this.name = 'UserVerificationRequiredError';
  }
}

/** A company requires two steps and this passkey is the last way to give them. */
export class LastFactorError extends Error {
  constructor() {
    super('last second factor');
    this.name = 'LastFactorError';
  }
}

/** The person closed the browser's window, or no passkey of theirs is on this device. */
export class PasskeyCancelledError extends Error {
  constructor() {
    super('passkey cancelled');
    this.name = 'PasskeyCancelledError';
  }
}

/** This browser cannot use passkeys. */
export class PasskeysUnsupportedError extends Error {
  constructor() {
    super('passkeys unsupported');
    this.name = 'PasskeysUnsupportedError';
  }
}

/** Bytes to base64url without padding, as WebAuthn's JSON uses. */
export function toBase64Url(bytes: ArrayBuffer | Uint8Array): string {
  const view = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes);
  let text = '';
  for (const b of view) text += String.fromCharCode(b);
  return btoa(text).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

/** base64url (with or without padding) to bytes. */
export function fromBase64Url(value: string): Uint8Array<ArrayBuffer> {
  const base64 = value.replace(/-/g, '+').replace(/_/g, '/');
  const text = atob(base64 + '='.repeat((4 - (base64.length % 4)) % 4));
  const out = new Uint8Array(new ArrayBuffer(text.length));
  for (let i = 0; i < text.length; i++) out[i] = text.charCodeAt(i);
  return out;
}

type Rec = Record<string, unknown>;
const isRec = (v: unknown): v is Rec => typeof v === 'object' && v !== null;
const publicKeyOf = (options: Rec): Rec => (isRec(options.publicKey) ? options.publicKey : options);

function descriptors(list: unknown): PublicKeyCredentialDescriptor[] | undefined {
  if (!Array.isArray(list)) return undefined;
  return list.filter(isRec).map((d) => ({
    type: 'public-key',
    id: fromBase64Url(String(d.id ?? '')),
    ...(Array.isArray(d.transports) ? { transports: d.transports.map(String) as AuthenticatorTransport[] } : {}),
  }));
}

/** The server's creation options with their binary fields as bytes, for navigator.credentials.create. */
export function creationOptions(options: Rec): PublicKeyCredentialCreationOptions {
  const pk = publicKeyOf(options);
  const user = isRec(pk.user) ? pk.user : {};
  return {
    ...(pk as unknown as PublicKeyCredentialCreationOptions),
    challenge: fromBase64Url(String(pk.challenge ?? '')),
    user: { ...(user as unknown as PublicKeyCredentialUserEntity), id: fromBase64Url(String(user.id ?? '')) },
    excludeCredentials: descriptors(pk.excludeCredentials),
  };
}

/** The server's request options with their binary fields as bytes, for navigator.credentials.get. */
export function requestOptions(options: Rec): PublicKeyCredentialRequestOptions {
  const pk = publicKeyOf(options);
  return {
    ...(pk as unknown as PublicKeyCredentialRequestOptions),
    challenge: fromBase64Url(String(pk.challenge ?? '')),
    allowCredentials: descriptors(pk.allowCredentials),
  };
}

/** What a created or used credential carries: the part of PublicKeyCredential the server reads. */
export interface RawCredential {
  id: string;
  rawId: ArrayBuffer;
  type: string;
  authenticatorAttachment?: string | null;
  clientExtensionResults: Rec;
  response: {
    clientDataJSON: ArrayBuffer;
    attestationObject?: ArrayBuffer;
    transports?: string[];
    authenticatorData?: ArrayBuffer;
    signature?: ArrayBuffer;
    userHandle?: ArrayBuffer | null;
  };
}

/** A credential as the JSON the server expects (the shape of PublicKeyCredential.toJSON()). */
export function credentialJSON(c: RawCredential): PasskeyCredential {
  const r = c.response;
  const response: Rec = { clientDataJSON: toBase64Url(r.clientDataJSON) };
  if (r.attestationObject) response.attestationObject = toBase64Url(r.attestationObject);
  if (r.transports) response.transports = r.transports;
  if (r.authenticatorData) response.authenticatorData = toBase64Url(r.authenticatorData);
  if (r.signature) response.signature = toBase64Url(r.signature);
  if (r.userHandle) response.userHandle = toBase64Url(r.userHandle);
  return {
    id: c.id,
    rawId: toBase64Url(c.rawId),
    type: c.type,
    ...(c.authenticatorAttachment ? { authenticatorAttachment: c.authenticatorAttachment } : {}),
    clientExtensionResults: c.clientExtensionResults,
    response,
  };
}
