import { describe, expect, it } from 'vitest';

import { checkUrl, checkWritten, embeddedShare, isLive } from './knowledge';

describe('knowledge (spec 0041)', () => {
  it('checks an article and a FAQ like the backend', () => {
    expect(checkWritten({ kind: 'article', title: ' ', body: 'x', publish: true })).toEqual({ title: 'required' });
    expect(checkWritten({ kind: 'faq', title: 'q'.repeat(301), body: ' ', publish: true })).toEqual({
      title: 'too_long',
      body: 'required',
    });
    expect(checkWritten({ kind: 'article', title: 'Envíos', body: 'En 48 horas.', publish: false })).toEqual({});
  });

  it('accepts only http and https addresses', () => {
    expect(checkUrl('')).toBe('required');
    expect(checkUrl('ftp://example.com')).toBe('invalid');
    expect(checkUrl('no es una dirección')).toBe('invalid');
    expect(checkUrl('https://user:pw@example.com')).toBe('invalid');
    expect(checkUrl(' https://example.com/envios ')).toBeNull();
  });

  it('says what reaches the AI and how far its embeddings got', () => {
    expect(isLive({ status: 'published' })).toBe(true);
    expect(isLive({ status: 'ready' })).toBe(true);
    expect(isLive({ status: 'draft' })).toBe(false);
    expect(embeddedShare({ chunks: 0, embedded: 0 })).toBeNull();
    expect(embeddedShare({ chunks: 4, embedded: 2 })).toBe(0.5);
  });
});
