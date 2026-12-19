// The last searches of this person in this company, only on this device (§15 P6). Storage may
// be blocked or full: then nothing is kept, and the screen still works.
import { addRecent } from '../../domain/search';

const key = (tenantId: string) => `omni.search.recent.${tenantId}`;

export function readRecent(tenantId: string | undefined): string[] {
  if (!tenantId) return [];
  try {
    const v: unknown = JSON.parse(localStorage.getItem(key(tenantId)) ?? '[]');
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string').slice(0, 5) : [];
  } catch {
    return [];
  }
}

export function saveRecent(tenantId: string | undefined, q: string): string[] {
  if (!tenantId) return [];
  const list = addRecent(readRecent(tenantId), q);
  try {
    localStorage.setItem(key(tenantId), JSON.stringify(list));
  } catch {
    // Blocked storage: the list lives only on screen.
  }
  return list;
}

export function clearRecent(tenantId: string | undefined): void {
  if (!tenantId) return;
  try {
    localStorage.removeItem(key(tenantId));
  } catch {
    // Nothing to remove.
  }
}
