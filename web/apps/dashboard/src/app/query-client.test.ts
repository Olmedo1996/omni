import { describe, expect, it, vi } from 'vitest';

import { ActiveTenantChangedError, NoActiveTenantError } from '@/modules/tenancy';

import { createQueryClient } from './query-client';

describe('createQueryClient', () => {
  it('tells apart a lost company and a company switched in another tab', async () => {
    const onNoActiveTenant = vi.fn();
    const onActiveTenantChanged = vi.fn();
    const qc = createQueryClient({ onNoActiveTenant, onActiveTenantChanged });
    const changed = vi.fn().mockRejectedValue(new ActiveTenantChangedError());
    await expect(qc.fetchQuery({ queryKey: ['a'], queryFn: changed })).rejects.toBeInstanceOf(ActiveTenantChangedError);
    await expect(
      qc.fetchQuery({ queryKey: ['b'], queryFn: () => Promise.reject(new NoActiveTenantError()) }),
    ).rejects.toBeInstanceOf(NoActiveTenantError);
    expect(onActiveTenantChanged).toHaveBeenCalledTimes(1);
    expect(onNoActiveTenant).toHaveBeenCalledTimes(1);
    expect(changed).toHaveBeenCalledTimes(1);
  });
});
