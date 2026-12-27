// The failures of the sales pipeline the screens tell apart.

/** The deal or pipeline changed since it was read: the screen reads it again. */
export class DealConflictError extends Error {
  constructor() {
    super('deal version conflict');
    this.name = 'DealConflictError';
  }
}

/** A stage still holds open deals and cannot be archived or change kind. */
export class StageNotEmptyError extends Error {
  constructor() {
    super('stage not empty');
    this.name = 'StageNotEmptyError';
  }
}

/** The person may not do that. */
export class DealForbiddenError extends Error {
  constructor() {
    super('deal forbidden');
    this.name = 'DealForbiddenError';
  }
}

/** The deal, the pipeline or the stage is not there (deleted or archived). */
export class DealNotFoundError extends Error {
  constructor() {
    super('deal not found');
    this.name = 'DealNotFoundError';
  }
}

/** The fields the backend refused, by name, with their codes. */
export class DealValidationError extends Error {
  constructor(readonly fields: { field: string; code: string }[]) {
    super('deal validation failed');
    this.name = 'DealValidationError';
  }
  /** The code of a field, or of the first field under a prefix. */
  code(field: string): string | null {
    return this.fields.find((f) => f.field === field || f.field.startsWith(`${field}.`))?.code ?? null;
  }
}
