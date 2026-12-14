import { describe, expect, it } from 'vitest';

import { devProxy } from '../../dev-proxy';

describe('dev server proxy', () => {
  it('forwards WebSocket upgrades to the API, so realtime works in development', () => {
    expect(devProxy['/api']).toEqual({ target: 'http://127.0.0.1:8080', ws: true });
  });
});
