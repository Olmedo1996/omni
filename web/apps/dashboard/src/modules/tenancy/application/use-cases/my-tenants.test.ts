import { describe, expect, it, vi } from 'vitest';

import type { MyTenants } from '../../domain/tenant';
import { fakeTenancyApi } from './fake-tenancy-api';
import { createEnsureActiveTenant, createListMyTenants } from './my-tenants';

const acme = { id: 't1', name: 'Acme', role: 'admin' as const, lastUsedAt: new Date('2026-12-01') };
const beta = { id: 't2', name: 'Beta', role: 'agent' as const, lastUsedAt: new Date('2026-12-05') };
const gamma = { id: 't3', name: 'Gamma', role: 'agent' as const, lastUsedAt: null };

describe('ensureActiveTenant', () => {
  it('keeps the active company of the session', async () => {
    const setActiveTenant = vi.fn();
    const ensure = createEnsureActiveTenant(
      fakeTenancyApi({ listMyTenants: async () => ({ items: [acme, beta], activeTenantId: 't1' }), setActiveTenant }),
    );
    expect(await ensure()).toEqual({ id: 't1', name: 'Acme', role: 'admin' });
    expect(setActiveTenant).not.toHaveBeenCalled();
  });

  it('activates the most recently used company when the session has none', async () => {
    const setActiveTenant = vi.fn(async (id: string) => ({ id, name: 'Beta', role: 'agent' as const }));
    const ensure = createEnsureActiveTenant(
      fakeTenancyApi({
        listMyTenants: async () => ({ items: [gamma, acme, beta], activeTenantId: null }),
        setActiveTenant,
      }),
    );
    expect(await ensure()).toEqual({ id: 't2', name: 'Beta', role: 'agent' });
    expect(setActiveTenant).toHaveBeenCalledWith('t2');
  });

  it('returns null without companies (→ /welcome)', async () => {
    const ensure = createEnsureActiveTenant(
      fakeTenancyApi({ listMyTenants: async () => ({ items: [], activeTenantId: null }) }),
    );
    expect(await ensure()).toBeNull();
  });
});

it('lists my companies, most recently used first', async () => {
  const mine: MyTenants = { items: [gamma, acme, beta], activeTenantId: 't1' };
  const list = createListMyTenants(fakeTenancyApi({ listMyTenants: async () => mine }));
  expect((await list()).items.map((t) => t.id)).toEqual(['t2', 't1', 't3']);
});
