// Errors the teams use cases can return. The adapter translates the problem `code` into these;
// presentation turns them into messages (spec 0019 §5).

class TeamsError extends Error {
  constructor(name: string, message: string) {
    super(message);
    this.name = name;
  }
}

export class ForbiddenError extends TeamsError {
  constructor() {
    super('ForbiddenError', 'forbidden');
  }
}
/** The team does not exist in the company (another company's team gives the same answer). */
export class NotFoundError extends TeamsError {
  constructor() {
    super('NotFoundError', 'not found');
  }
}
export class TeamNameTakenError extends TeamsError {
  constructor() {
    super('TeamNameTakenError', 'team name taken');
  }
}
export class TeamLimitReachedError extends TeamsError {
  constructor() {
    super('TeamLimitReachedError', 'team limit reached');
  }
}
/** Someone chosen is not a person of the company, or there are too many at once. */
export class InvalidMemberError extends TeamsError {
  constructor() {
    super('InvalidMemberError', 'invalid member');
  }
}

export class RateLimitedError extends TeamsError {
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

export class ValidationError extends TeamsError {
  readonly fields: FieldError[];

  constructor(fields: FieldError[]) {
    super('ValidationError', 'validation failed');
    this.fields = fields;
  }
}
