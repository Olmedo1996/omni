import { describe, expect, it } from 'vitest';

import { creationOptions, credentialJSON, fromBase64Url, requestOptions, toBase64Url } from './passkey';

const bytes = (...b: number[]) => new Uint8Array(b);

describe('passkey JSON', () => {
  it('round-trips base64url without padding', () => {
    const b = bytes(0xfb, 0xff, 0x00, 0x10);
    expect(toBase64Url(b)).toBe('-_8AEA');
    expect([...fromBase64Url('-_8AEA')]).toEqual([...b]);
    expect([...fromBase64Url('-_8AEA==')]).toEqual([...b]);
  });

  it('turns the binary fields of the options into bytes', () => {
    const create = creationOptions({
      publicKey: {
        challenge: 'AQID',
        rp: { id: 'app.example.com', name: 'omni' },
        user: { id: 'BAU', name: 'ana@example.com', displayName: 'Ana' },
        excludeCredentials: [{ type: 'public-key', id: 'Bgc', transports: ['internal'] }],
        authenticatorSelection: { residentKey: 'required', userVerification: 'required' },
      },
    });
    expect([...new Uint8Array(create.challenge as ArrayBuffer)]).toEqual([1, 2, 3]);
    expect([...new Uint8Array(create.user.id as ArrayBuffer)]).toEqual([4, 5]);
    expect(create.excludeCredentials?.[0]?.transports).toEqual(['internal']);
    expect(create.authenticatorSelection?.userVerification).toBe('required');

    const get = requestOptions({ publicKey: { challenge: 'AQID', userVerification: 'required' } });
    expect(get.allowCredentials).toBeUndefined();
    expect(get.userVerification).toBe('required');
  });

  it('writes the answer the server reads', () => {
    const json = credentialJSON({
      id: 'Bgc',
      rawId: bytes(6, 7).buffer,
      type: 'public-key',
      authenticatorAttachment: 'platform',
      clientExtensionResults: {},
      response: {
        clientDataJSON: bytes(1).buffer,
        authenticatorData: bytes(2).buffer,
        signature: bytes(3).buffer,
        userHandle: null,
      },
    });
    expect(json).toEqual({
      id: 'Bgc',
      rawId: 'Bgc',
      type: 'public-key',
      authenticatorAttachment: 'platform',
      clientExtensionResults: {},
      response: { clientDataJSON: 'AQ', authenticatorData: 'Ag', signature: 'Aw' },
    });
  });
});
