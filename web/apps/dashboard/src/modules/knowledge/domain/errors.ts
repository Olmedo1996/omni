// Errors the knowledge adapter returns. It translates the problem `code` into these;
// presentation turns them into messages (spec 0041).

class KnowledgeError extends Error {
  constructor(name: string, message: string) {
    super(message);
    this.name = name;
  }
}

export class ForbiddenError extends KnowledgeError {
  constructor() {
    super('ForbiddenError', 'forbidden');
  }
}
export class NotFoundError extends KnowledgeError {
  constructor() {
    super('NotFoundError', 'not found');
  }
}
/** Someone else saved a change first: read it again. */
export class VersionConflictError extends KnowledgeError {
  constructor() {
    super('VersionConflictError', 'version conflict');
  }
}
export class UrlTakenError extends KnowledgeError {
  constructor() {
    super('UrlTakenError', 'url taken');
  }
}
/** Another help center, category or article already has that address. */
export class SlugTakenError extends KnowledgeError {
  constructor() {
    super('SlugTakenError', 'slug taken');
  }
}
export class LimitError extends KnowledgeError {
  constructor() {
    super('LimitError', 'limit reached');
  }
}

export interface FieldError {
  field: string;
  code: string;
}

export class ValidationError extends KnowledgeError {
  constructor(readonly fields: FieldError[]) {
    super('ValidationError', 'validation failed');
  }
}
