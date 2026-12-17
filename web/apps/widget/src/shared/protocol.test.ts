import { describe, expect, it } from 'vitest';

import { originOf, readToFrame, readToPage } from './protocol';

describe('protocol', () => {
  it('accepts only version 1 and the listed types', () => {
    expect(readToFrame({ v: 1, type: 'open' })).toEqual({ v: 1, type: 'open' });
    expect(readToFrame({ v: 2, type: 'open' })).toBeNull();
    expect(readToFrame({ v: 1, type: 'eval' })).toBeNull();
    expect(readToFrame('open')).toBeNull();
    expect(readToPage({ v: 1, type: 'ready' })).toEqual({ v: 1, type: 'ready' });
    expect(readToPage({ v: 1, type: 'init' })).toBeNull();
  });

  it('checks the fields a message needs', () => {
    expect(readToFrame({ v: 1, type: 'init', key: 'k', token: 't' })).toBeNull();
    expect(readToFrame({ v: 1, type: 'set-user', user: { identifier: 'u' } })).toBeNull();
    expect(readToFrame({ v: 1, type: 'set-user', user: { identifier: 'u', identifierHash: 'h' } })).not.toBeNull();
    expect(readToPage({ v: 1, type: 'unread', count: '3' })).toBeNull();
  });

  it('reads the origin of http and https addresses only', () => {
    expect(originOf('https://shop.example.com/a?b=1')).toBe('https://shop.example.com');
    expect(originOf('javascript:alert(1)')).toBeNull();
    expect(originOf('not a url')).toBeNull();
  });
});
