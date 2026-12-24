import { passkeysSupported } from '@/shared/browser/passkeys';

import {
  creationOptions,
  credentialJSON,
  PasskeyCancelledError,
  type PasskeyCredential,
  PasskeysUnsupportedError,
  type RawCredential,
  requestOptions,
} from '../domain/passkey';

// The browser's side of a passkey (spec 0046): navigator.credentials, with the JSON of domain/passkey.ts.

function toRaw(c: PublicKeyCredential): RawCredential {
  const r = c.response as AuthenticatorAttestationResponse & AuthenticatorAssertionResponse;
  return {
    id: c.id,
    rawId: c.rawId,
    type: c.type,
    authenticatorAttachment: c.authenticatorAttachment,
    clientExtensionResults: c.getClientExtensionResults() as Record<string, unknown>,
    response: {
      clientDataJSON: r.clientDataJSON,
      attestationObject: 'attestationObject' in r ? r.attestationObject : undefined,
      transports: typeof r.getTransports === 'function' ? r.getTransports() : undefined,
      authenticatorData: 'authenticatorData' in r ? r.authenticatorData : undefined,
      signature: 'signature' in r ? r.signature : undefined,
      userHandle: 'userHandle' in r ? r.userHandle : undefined,
    },
  };
}

/** The window was closed, timed out, or no passkey fits: nothing to report as an error. */
function cancelled(err: unknown): Error {
  if (err instanceof DOMException && (err.name === 'NotAllowedError' || err.name === 'AbortError'))
    return new PasskeyCancelledError();
  return err instanceof Error ? err : new Error(String(err));
}

/** Creates a passkey for the server's options and returns the answer as JSON. */
export async function createPasskey(options: Record<string, unknown>): Promise<PasskeyCredential> {
  if (!passkeysSupported()) throw new PasskeysUnsupportedError();
  try {
    const c = await navigator.credentials.create({ publicKey: creationOptions(options) });
    if (!(c instanceof PublicKeyCredential)) throw new PasskeyCancelledError();
    return credentialJSON(toRaw(c));
  } catch (err) {
    throw cancelled(err);
  }
}

/** Asks the browser for a passkey for the server's options and returns the answer as JSON. */
export async function getPasskey(options: Record<string, unknown>): Promise<PasskeyCredential> {
  if (!passkeysSupported()) throw new PasskeysUnsupportedError();
  try {
    const c = await navigator.credentials.get({ publicKey: requestOptions(options) });
    if (!(c instanceof PublicKeyCredential)) throw new PasskeyCancelledError();
    return credentialJSON(toRaw(c));
  } catch (err) {
    throw cancelled(err);
  }
}
