/**
 * What tenancy needs from the session, which belongs to identity: the composition root implements
 * it with identity's use cases, so neither module imports the other (spec 0004 plan §7).
 */
export interface SessionPort {
  /** Whether this browser has a valid session. */
  hasSession(): Promise<boolean>;
  /** Closes the session (the invitation is for another email). */
  logout(): Promise<void>;
}

/** Where the invitation token waits while the person logs in (never in a URL). */
export interface InvitationTokenStore {
  get(): string | null;
  set(token: string): void;
  clear(): void;
}
