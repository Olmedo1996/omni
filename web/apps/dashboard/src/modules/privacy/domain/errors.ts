export class PrivacyForbiddenError extends Error {
  constructor() {
    super('privacy: forbidden');
    this.name = 'PrivacyForbiddenError';
  }
}

/** Someone else saved the rules meanwhile (409 version_conflict). */
export class PrivacyVersionConflictError extends Error {
  constructor() {
    super('privacy: version conflict');
    this.name = 'PrivacyVersionConflictError';
  }
}

/** A company rule the server refused (422 invalid_pattern), with its index. */
export class PrivacyInvalidPatternError extends Error {
  constructor(readonly index: number) {
    super('privacy: invalid pattern');
    this.name = 'PrivacyInvalidPatternError';
  }
}

export class PrivacyRateLimitedError extends Error {
  constructor() {
    super('privacy: too many tries');
    this.name = 'PrivacyRateLimitedError';
  }
}

/** A review of the history is already running (409 review_running). */
export class PrivacyReviewRunningError extends Error {
  constructor() {
    super('privacy: review running');
    this.name = 'PrivacyReviewRunningError';
  }
}

/** Spec 0085: days out of bounds or a tag that cannot be one (422 out_of_range, invalid_tag). */
export class PrivacyRetentionInvalidError extends Error {
  constructor() {
    super('retention invalid');
    this.name = 'PrivacyRetentionInvalidError';
  }
}
