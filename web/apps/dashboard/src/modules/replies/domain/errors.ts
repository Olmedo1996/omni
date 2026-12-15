// Errors the replies adapter returns. It translates the problem `code` into these;
// presentation turns them into messages (spec 0024 §7).

import type { ProblemReason } from './reply';

class RepliesError extends Error {
  constructor(name: string, message: string) {
    super(message);
    this.name = name;
  }
}

export class ForbiddenError extends RepliesError {
  constructor() {
    super('ForbiddenError', 'forbidden');
  }
}
export class NotFoundError extends RepliesError {
  constructor() {
    super('NotFoundError', 'not found');
  }
}
export class ShortcutTakenError extends RepliesError {
  constructor() {
    super('ShortcutTakenError', 'shortcut taken');
  }
}
export class NameTakenError extends RepliesError {
  constructor() {
    super('NameTakenError', 'name taken');
  }
}
/** Someone else saved a change first: read it again. */
export class VersionConflictError extends RepliesError {
  constructor() {
    super('VersionConflictError', 'version conflict');
  }
}
export class UnknownVariableError extends RepliesError {
  constructor() {
    super('UnknownVariableError', 'unknown variable');
  }
}
/** An action is not valid: a team or a person that is not of the company, or a bad combination. */
export class InvalidActionError extends RepliesError {
  constructor() {
    super('InvalidActionError', 'invalid action');
  }
}
export class LimitReachedError extends RepliesError {
  constructor() {
    super('LimitReachedError', 'limit reached');
  }
}
/** The macro changed after the preview was read. */
export class MacroChangedError extends RepliesError {
  constructor() {
    super('MacroChangedError', 'macro changed');
  }
}
export class KeyReusedError extends RepliesError {
  constructor() {
    super('KeyReusedError', 'idempotency key reused');
  }
}

export interface ActionProblem {
  index: number;
  reason: ProblemReason;
}

/** Some action cannot be done now; nothing was applied. */
export class NotApplicableError extends RepliesError {
  readonly problems: ActionProblem[];

  constructor(problems: ActionProblem[]) {
    super('NotApplicableError', 'macro not applicable');
    this.problems = problems;
  }
}

export class RateLimitedError extends RepliesError {
  readonly retryAfterSeconds: number;

  constructor(retryAfterSeconds: number) {
    super('RateLimitedError', `rate limited for ${retryAfterSeconds}s`);
    this.retryAfterSeconds = retryAfterSeconds;
  }
}

export interface FieldError {
  field: string;
  code: string;
}

export class ValidationError extends RepliesError {
  readonly fields: FieldError[];

  constructor(fields: FieldError[]) {
    super('ValidationError', 'validation failed');
    this.fields = fields;
  }
}
