// Errors the AI adapter returns. It translates the problem `code` into these; presentation turns
// them into messages (spec 0040 §7).

import type { FailureReason, FieldProblem } from './ai';

class AiError extends Error {
  constructor(name: string, message: string) {
    super(message);
    this.name = name;
  }
}

export class ForbiddenError extends AiError {
  constructor() {
    super('ForbiddenError', 'forbidden');
  }
}
export class NotFoundError extends AiError {
  constructor() {
    super('NotFoundError', 'not found');
  }
}
export class NameTakenError extends AiError {
  constructor() {
    super('NameTakenError', 'provider name taken');
  }
}
/** Another external action has that name (spec 0064). */
export class ActionNameTakenError extends AiError {
  constructor() {
    super('ActionNameTakenError', 'action name taken');
  }
}
export class ModelTakenError extends AiError {
  constructor() {
    super('ModelTakenError', 'model taken');
  }
}
/** Someone else saved a change first: read it again. */
export class VersionConflictError extends AiError {
  constructor() {
    super('VersionConflictError', 'version conflict');
  }
}
/** The feature has no model. */
export class NotConfiguredError extends AiError {
  constructor() {
    super('NotConfiguredError', 'not configured');
  }
}
/** The admin turned the AI off. */
export class DisabledError extends AiError {
  constructor() {
    super('DisabledError', 'disabled');
  }
}
export class BudgetReachedError extends AiError {
  constructor() {
    super('BudgetReachedError', 'budget reached');
  }
}
export class DailyLimitError extends AiError {
  constructor() {
    super('DailyLimitError', 'daily limit');
  }
}
/** The provider did not answer; nothing was charged. */
export class ProviderFailedError extends AiError {
  constructor(readonly reason: FailureReason) {
    super('ProviderFailedError', `provider failed: ${reason}`);
  }
}
export class ValidationError extends AiError {
  constructor(readonly fields: FieldProblem[]) {
    super('ValidationError', 'validation failed');
  }
}
