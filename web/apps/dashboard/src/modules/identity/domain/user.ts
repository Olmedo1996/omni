// Domain of the identity module: pure types and rules (no React, no fetch).

/** A person with an account. Global: access to each tenant comes from memberships (spec 0004). */
export interface User {
  id: string;
  email: string;
  displayName: string;
}
