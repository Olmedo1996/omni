/** An HTTP response an adapter cannot turn into a domain result (5xx, 429, unexpected body). */
export class ApiError extends Error {
  readonly status: number;

  constructor(status: number) {
    super(`API request failed with status ${status}`);
    this.name = 'ApiError';
    this.status = status;
  }
}
