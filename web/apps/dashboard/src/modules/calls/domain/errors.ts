// The failures of calls the screens tell apart.

export interface FieldProblem {
  field: string;
  code: string;
}

export class CallValidationError extends Error {
  constructor(readonly fields: FieldProblem[]) {
    super('calls validation failed');
    this.name = 'CallValidationError';
  }
}

/**
 * A refusal with its own code: call_taken, call_ended, agent_busy, not_your_call, invalid_sdp,
 * provider_failed, version_conflict, not_whatsapp, provider_rejected.
 */
export class CallProblemError extends Error {
  constructor(readonly code: string) {
    super(`calls: ${code}`);
    this.name = 'CallProblemError';
  }
}

export class CallForbiddenError extends Error {
  constructor() {
    super('calls forbidden');
    this.name = 'CallForbiddenError';
  }
}

export class CallNotFoundError extends Error {
  constructor() {
    super('call not found');
    this.name = 'CallNotFoundError';
  }
}
