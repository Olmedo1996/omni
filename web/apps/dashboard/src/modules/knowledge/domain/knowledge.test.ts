import { describe, expect, it } from 'vitest';

import {
  canBePublic,
  checkCenterSlug,
  checkHelpCenter,
  checkItemSlug,
  checkUrl,
  checkWritten,
  embeddedShare,
  helpCenterUrl,
  isLive,
  move,
} from './knowledge';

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

describe('help center (spec 0049)', () => {
  const fields = {
    enabled: true,
    slug: 'acme',
    name: 'Ayuda de Acme',
    welcome: '',
    color: '#2563eb',
    websiteUrl: '',
    chatInboxId: null,
    noindex: false,
  };

  it('checks the address of the center', () => {
    expect(checkCenterSlug('acme')).toBeNull();
    expect(checkCenterSlug(' Acme-Ayuda ')).toBeNull();
    expect(checkCenterSlug('')).toBe('required');
    expect(checkCenterSlug('ab')).toBe('invalid');
    expect(checkCenterSlug('-acme')).toBe('invalid');
    expect(checkCenterSlug('ac--me')).toBe('invalid');
    expect(checkCenterSlug('a'.repeat(41))).toBe('invalid');
    expect(checkCenterSlug('admin')).toBe('reserved');
  });

  it('checks the address of an article or a category', () => {
    expect(checkItemSlug('envios-gratis')).toBeNull();
    expect(checkItemSlug('a')).toBeNull();
    expect(checkItemSlug('')).toBe('required');
    expect(checkItemSlug('Envios')).toBe('invalid');
    expect(checkItemSlug('envios-')).toBe('invalid');
    expect(checkItemSlug('a'.repeat(81), 80)).toBe('invalid');
  });

  it('checks the settings like the backend', () => {
    expect(checkHelpCenter(fields)).toEqual({});
    expect(
      checkHelpCenter({
        ...fields,
        slug: 'api',
        name: ' ',
        color: 'blue',
        websiteUrl: 'tienda',
        welcome: 'x'.repeat(301),
      }),
    ).toEqual({ slug: 'reserved', name: 'required', color: 'invalid', websiteUrl: 'invalid', welcome: 'too_long' });
  });

  it('only shows published articles and FAQs', () => {
    expect(canBePublic({ kind: 'article', status: 'published' })).toBe(true);
    expect(canBePublic({ kind: 'faq', status: 'published' })).toBe(true);
    expect(canBePublic({ kind: 'article', status: 'draft' })).toBe(false);
    expect(canBePublic({ kind: 'page', status: 'published' })).toBe(false);
  });

  it('builds the public address on the panel origin', () => {
    expect(helpCenterUrl('https://omni.example/', 'acme')).toBe('https://omni.example/help/acme');
    expect(helpCenterUrl('https://omni.example', 'acme', 'envios')).toBe('https://omni.example/help/acme/a/envios');
  });

  it('moves a category one place and keeps the list at the edges', () => {
    expect(move(['a', 'b', 'c'], 1, -1)).toEqual(['b', 'a', 'c']);
    expect(move(['a', 'b', 'c'], 1, 1)).toEqual(['a', 'c', 'b']);
    expect(move(['a', 'b', 'c'], 0, -1)).toEqual(['a', 'b', 'c']);
    expect(move(['a', 'b', 'c'], 2, 1)).toEqual(['a', 'b', 'c']);
  });
});
