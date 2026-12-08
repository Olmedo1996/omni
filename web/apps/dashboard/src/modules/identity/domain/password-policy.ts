// Visual help only: the backend decides (common passwords, password equal to the email).

import { LIMITS } from '@/shared/limits';

export const PASSWORD_MIN_LENGTH = LIMITS.passwordMin;
export const PASSWORD_MAX_LENGTH = LIMITS.passwordMax;

/** Length in Unicode characters, as the backend counts it (not UTF-16 units). */
export function passwordLength(password: string): number {
  return [...password].length;
}
