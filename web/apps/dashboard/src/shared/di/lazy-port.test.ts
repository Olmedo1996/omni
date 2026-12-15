import { describe, expect, it, vi } from 'vitest';

import { lazyPort } from './lazy-port';

interface Port {
  get(id: string): Promise<string>;
  fail(): Promise<void>;
}

describe('lazyPort', () => {
  it('loads the adapter once, on the first call, and passes the arguments', async () => {
    const load = vi.fn(
      async (): Promise<Port> => ({
        get: async (id) => `got ${id}`,
        fail: async () => {
          throw new Error('nope');
        },
      }),
    );
    const port = lazyPort(load);
    expect(load).not.toHaveBeenCalled();
    await expect(port.get('a')).resolves.toBe('got a');
    await expect(port.get('b')).resolves.toBe('got b');
    await expect(port.fail()).rejects.toThrow('nope');
    expect(load).toHaveBeenCalledTimes(1);
  });

  it('is not mistaken for a promise', async () => {
    const port = lazyPort(async (): Promise<Port> => ({ get: async () => '', fail: async () => {} }));
    await expect(Promise.resolve(port)).resolves.toBe(port);
  });
});
