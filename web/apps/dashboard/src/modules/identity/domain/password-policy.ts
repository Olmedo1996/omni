// Visual help only: the backend decides (common passwords, password equal to the email).

export const PASSWORD_MIN_LENGTH = 10;
export const PASSWORD_MAX_LENGTH = 128;

/** Length in Unicode characters, as the backend counts it (not UTF-16 units). */
export function passwordLength(password: string): number {
  return [...password].length;
}
