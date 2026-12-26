import type { CustomRoleRef } from './custom-role';
import type { Role } from './role';

export type Locale = 'es' | 'en';

/** One of the companies of the signed-in user. */
export interface TenantSummary {
  id: string;
  name: string;
  role: Role;
  lastUsedAt: Date | null;
  /** What the person may do there (spec 0056), with their custom role. */
  permissions?: readonly string[];
  customRole?: CustomRoleRef | null;
}

export interface MyTenants {
  items: TenantSummary[];
  /** The active company of the session, null when there is none. */
  activeTenantId: string | null;
}

/** The active company of the session after choosing, creating or joining one. */
export interface ActiveTenant {
  id: string;
  name: string;
  role: Role;
  /** Present when it came from the list of the person's companies (spec 0056). */
  permissions?: readonly string[];
  customRole?: CustomRoleRef | null;
}

/** General settings of the active company and the role of who asks. */
export interface TenantSettings {
  id: string;
  name: string;
  defaultLocale: Locale;
  timeZone: string;
  /** Optimistic concurrency: send it back when saving. */
  version: number;
  myRole: Role;
}

export interface SettingsChanges {
  name?: string;
  defaultLocale?: Locale;
  timeZone?: string;
}

export interface NewTenant {
  name: string;
  defaultLocale?: Locale;
  timeZone?: string;
}

/** The company the session should use: the active one, else the most recently used. */
export function pickTenant(mine: MyTenants): TenantSummary | null {
  const active = mine.items.find((t) => t.id === mine.activeTenantId);
  if (active) return active;
  const time = (t: TenantSummary) => t.lastUsedAt?.getTime() ?? -Infinity;
  return [...mine.items].sort((a, b) => time(b) - time(a) || a.name.localeCompare(b.name))[0] ?? null;
}
