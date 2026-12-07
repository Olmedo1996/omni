/** An open session of the user (one per browser where they logged in). */
export interface Session {
  id: string;
  userAgent?: string;
  ip?: string;
  createdAt: Date;
  lastSeenAt: Date;
  /** True for the session of this browser. */
  current: boolean;
}
