// A person's signature in the active company (spec 0080). Plain data: no framework, no HTTP.

/** Where the composer starts with the signature on. */
export type SignDefault = 'email' | 'all' | 'none';
export const SIGN_DEFAULTS: readonly SignDefault[] = ['email', 'all', 'none'];

/** The longest signature, in characters (spec 0080 §5). */
export const MAX_SIGNATURE = 1000;

export interface Signature {
  /** Empty when the person has none. */
  body: string;
  defaultOn: SignDefault;
}
