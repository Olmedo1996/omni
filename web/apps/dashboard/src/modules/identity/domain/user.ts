// Domain of the identity module: pure types and rules (no React, no fetch).

export type Locale = 'es' | 'en';

/** A person with an account. Global: access to each tenant comes from memberships (spec 0004). */
export interface User {
  id: string;
  email: string;
  displayName: string;
  locale: Locale;
  /** IANA time zone, for example Europe/Madrid. */
  timeZone: string;
  emailVerified: boolean;
}
