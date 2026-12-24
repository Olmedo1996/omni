// Errors the surveys adapter returns; presentation turns them into messages (spec 0042 §7).

class CsatError extends Error {
  constructor(name: string, message: string) {
    super(message);
    this.name = name;
  }
}

export class ForbiddenError extends CsatError {
  constructor() {
    super('ForbiddenError', 'forbidden');
  }
}
export class NotFoundError extends CsatError {
  constructor() {
    super('NotFoundError', 'not found');
  }
}
/** Someone else saved the survey first: read it again. */
export class VersionConflictError extends CsatError {
  constructor() {
    super('VersionConflictError', 'version conflict');
  }
}
/** The survey no longer takes answers. */
export class ClosedError extends CsatError {
  constructor() {
    super('ClosedError', 'survey closed');
  }
}

export interface FieldError {
  field: string;
  code: string;
}

export class ValidationError extends CsatError {
  constructor(readonly fields: FieldError[]) {
    super('ValidationError', 'validation failed');
  }
}
