/** A report took longer than the server allows (503 report_timeout). */
export class ReportTimeoutError extends Error {
  constructor() {
    super('report_timeout');
    this.name = 'ReportTimeoutError';
  }
}

/** Too many reports in a minute (429). */
export class RateLimitedError extends Error {
  constructor(readonly retryAfterSeconds: number) {
    super('rate_limited');
    this.name = 'RateLimitedError';
  }
}
