// The failures of flows the screens tell apart (spec 0063).
import type { Problem } from './flow';

/** The flow changed since it was read (another tab or person): the screen reads it again. */
export class FlowConflictError extends Error {
  constructor() {
    super('flow version conflict');
    this.name = 'FlowConflictError';
  }
}

/** The flow is archived: restore it to change it. */
export class FlowArchivedError extends Error {
  constructor() {
    super('flow archived');
    this.name = 'FlowArchivedError';
  }
}

/** The flow ran in conversations, so it is archived instead of deleted. */
export class FlowHasRunsError extends Error {
  constructor() {
    super('flow has runs');
    this.name = 'FlowHasRunsError';
  }
}

export class FlowNotFoundError extends Error {
  constructor() {
    super('flow not found');
    this.name = 'FlowNotFoundError';
  }
}

export class FlowForbiddenError extends Error {
  constructor() {
    super('flow forbidden');
    this.name = 'FlowForbiddenError';
  }
}

/** The fields the backend refused, by name, with their codes. */
export class FlowValidationError extends Error {
  constructor(readonly fields: { field: string; code: string }[]) {
    super('flow validation failed');
    this.name = 'FlowValidationError';
  }
}

/** Publishing found blocks that need attention: the builder marks them. */
export class FlowNotPublishableError extends Error {
  constructor(readonly problems: Problem[]) {
    super('flow not publishable');
    this.name = 'FlowNotPublishableError';
  }
}
