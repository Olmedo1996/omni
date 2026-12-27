// The failures of campaigns the screens tell apart.

/** The campaign changed since it was read: read it again. */
export class CampaignConflictError extends Error {
  constructor() {
    super('campaign version conflict');
    this.name = 'CampaignConflictError';
  }
}

/** Not possible in the campaign's state (it moved meanwhile). */
export class CampaignStateError extends Error {
  constructor() {
    super('campaign invalid transition');
    this.name = 'CampaignStateError';
  }
}

/** The person may not do that. */
export class CampaignForbiddenError extends Error {
  constructor() {
    super('campaign forbidden');
    this.name = 'CampaignForbiddenError';
  }
}

/** The fields the backend refused, by name, with their codes. */
export class CampaignValidationError extends Error {
  constructor(readonly fields: { field: string; code: string }[]) {
    super('campaign validation failed');
    this.name = 'CampaignValidationError';
  }
  /** The code of a field, or of the first field under a prefix. */
  code(field: string): string | null {
    return this.fields.find((f) => f.field === field || f.field.startsWith(`${field}.`))?.code ?? null;
  }
}

/** The unsubscribe link is not one of a campaign mail (or was mistyped). */
export class UnsubscribeNotFoundError extends Error {
  constructor() {
    super('unsubscribe link not found');
    this.name = 'UnsubscribeNotFoundError';
  }
}
