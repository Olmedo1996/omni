// The failures of the catalog and the orders the screens tell apart.

export interface FieldProblem {
  field: string;
  code: string;
}

/** The server named the fields it did not take. */
export class CatalogValidationError extends Error {
  constructor(readonly fields: FieldProblem[]) {
    super('catalog validation failed');
    this.name = 'CatalogValidationError';
  }
}

/**
 * A refusal with its own code: version_conflict, sku_taken, order_closed, empty_order,
 * invalid_total, product_inactive, too_many_products, or a reason the conversation could not
 * send (reply_window_closed, contact_blocked…).
 */
export class CatalogProblemError extends Error {
  constructor(readonly code: string) {
    super(`catalog: ${code}`);
    this.name = 'CatalogProblemError';
  }
}

export class CatalogForbiddenError extends Error {
  constructor() {
    super('catalog forbidden');
    this.name = 'CatalogForbiddenError';
  }
}

export class CatalogNotFoundError extends Error {
  constructor() {
    super('catalog not found');
    this.name = 'CatalogNotFoundError';
  }
}
