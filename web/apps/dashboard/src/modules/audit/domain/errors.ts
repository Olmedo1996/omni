export class AuditForbiddenError extends Error {
  constructor() {
    super('audit: forbidden');
    this.name = 'AuditForbiddenError';
  }
}

export class AuditRateLimitedError extends Error {
  constructor() {
    super('audit: too many reads');
    this.name = 'AuditRateLimitedError';
  }
}
