import { describe, expect, it } from 'vitest';

import { safeRedirect } from './redirect';

describe('safeRedirect', () => {
  it.each([
    ['/', '/'],
    ['/settings/profile', '/settings/profile'],
    ['/conversations?status=open#top', '/conversations?status=open#top'],
  ])('keeps the internal path %s', (input, want) => {
    expect(safeRedirect(input)).toBe(want);
  });

  it.each([
    undefined,
    '',
    42,
    'https://evil.example',
    '//evil.example',
    '/\\evil.example',
    '/ok\\..\\evil',
    'javascript:alert(1)',
    '/\tevil',
    '/login',
    '/login?redirect=/x',
  ])('falls back to / for %s', (input) => {
    expect(safeRedirect(input)).toBe('/');
  });
});
