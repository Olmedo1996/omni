// Errors the search adapter returns (spec 0032 §7); presentation turns them into messages.

class SearchError extends Error {
  constructor(name: string, message: string) {
    super(message);
    this.name = name;
  }
}

/** The search took longer than the limit: a visible error, never an empty list (§4). */
export class SearchTimeoutError extends SearchError {
  constructor() {
    super('SearchTimeoutError', 'search timeout');
  }
}
export class QueryTooShortError extends SearchError {
  constructor() {
    super('QueryTooShortError', 'query too short');
  }
}
export class RateLimitedError extends SearchError {
  constructor(readonly retryAfterSeconds: number) {
    super('RateLimitedError', 'rate limited');
  }
}
