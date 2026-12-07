/** An HTTP response an adapter cannot turn into a domain result (5xx, 429, unexpected body). */
export class ApiError extends Error {
  readonly status: number;

  constructor(status: number) {
    super(`API request failed with status ${status}`);
    this.name = 'ApiError';
    this.status = status;
  }
}

/**
 * The session ended (expired, revoked or logged out elsewhere) in the middle of use (401). In
 * shared/ so every module's adapter raises the same class and the query client recognises it.
 */
export class UnauthenticatedError extends Error {
  constructor() {
    super('unauthenticated');
    this.name = 'UnauthenticatedError';
  }
}
