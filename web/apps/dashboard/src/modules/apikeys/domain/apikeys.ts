// Company API keys (spec 0043). Pure: no I/O.

export const EXPIRY_CHOICES = [30, 90, 365, 0] as const;
export type Expiry = (typeof EXPIRY_CHOICES)[number];

export type KeyState = 'active' | 'expired' | 'revoked';

export interface ApiKey {
  id: string;
  name: string;
  hint: string;
  readOnly: boolean;
  expiresAt: Date | null;
  createdByName: string;
  createdAt: Date;
  lastUsedAt: Date | null;
  revokedAt: Date | null;
  state: KeyState;
}

export interface NewKey {
  name: string;
  readOnly: boolean;
  expiresInDays: Expiry;
}

export const MAX_NAME = 80;

/** The problem of a name the backend would refuse, or null. */
export function nameProblem(name: string): 'required' | 'too_long' | null {
  const n = name.trim();
  if (!n) return 'required';
  if ([...n].length > MAX_NAME) return 'too_long';
  return null;
}
