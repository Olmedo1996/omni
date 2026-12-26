import { type ActiveTenant, type MyTenants, type NewTenant, pickTenant } from '../../domain/tenant';
import type { TenancyApiPort } from '../../ports/tenancy-api-port';

export type ListMyTenants = () => Promise<MyTenants>;
export type EnsureActiveTenant = () => Promise<ActiveTenant | null>;
export type SwitchTenant = (tenantId: string) => Promise<ActiveTenant>;
export type CreateTenant = (input: NewTenant) => Promise<ActiveTenant>;

/** The companies of the signed-in user, most recently used first. */
export function createListMyTenants(api: TenancyApiPort): ListMyTenants {
  return async () => {
    const mine = await api.listMyTenants();
    const time = (d: Date | null) => d?.getTime() ?? -Infinity;
    return { ...mine, items: [...mine.items].sort((a, b) => time(b.lastUsedAt) - time(a.lastUsedAt)) };
  };
}

/**
 * The company of the session (spec 0004 §9): the active one; without one, the most recently used
 * becomes active. null when the user belongs to no company (→ /welcome).
 */
export function createEnsureActiveTenant(api: TenancyApiPort): EnsureActiveTenant {
  return async () => {
    const mine = await api.listMyTenants();
    const pick = pickTenant(mine);
    if (!pick) return null;
    const extra = { permissions: pick.permissions, customRole: pick.customRole };
    if (pick.id === mine.activeTenantId) return { id: pick.id, name: pick.name, role: pick.role, ...extra };
    // The choice answers only the role: what the person may do comes from the list (spec 0056).
    return { ...(await api.setActiveTenant(pick.id)), ...extra };
  };
}

/** Makes another company active. Callers clear every cached query of the previous one. */
export function createSwitchTenant(api: TenancyApiPort): SwitchTenant {
  return (tenantId) => api.setActiveTenant(tenantId);
}

/** Creates a company with the user as admin; it becomes the active one. */
export function createCreateTenant(api: TenancyApiPort): CreateTenant {
  return (input) => api.createTenant({ ...input, name: input.name.trim() });
}
