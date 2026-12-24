// Errors the API keys adapter returns.

class ApiKeysError extends Error {
  constructor(name: string, message: string) {
    super(message);
    this.name = name;
  }
}

export class ForbiddenError extends ApiKeysError {
  constructor() {
    super('ForbiddenError', 'forbidden');
  }
}
export class NotFoundError extends ApiKeysError {
  constructor() {
    super('NotFoundError', 'not found');
  }
}
export class NameTakenError extends ApiKeysError {
  constructor() {
    super('NameTakenError', 'name taken');
  }
}
export class LimitReachedError extends ApiKeysError {
  constructor() {
    super('LimitReachedError', 'limit reached');
  }
}
export class ValidationError extends ApiKeysError {
  constructor(readonly fields: { field: string; code: string }[]) {
    super('ValidationError', 'validation failed');
  }
}
export class VersionConflictError extends ApiKeysError {
  constructor() {
    super('VersionConflictError', 'version conflict');
  }
}
export class DeliveryPendingError extends ApiKeysError {
  constructor() {
    super('DeliveryPendingError', 'delivery pending');
  }
}
