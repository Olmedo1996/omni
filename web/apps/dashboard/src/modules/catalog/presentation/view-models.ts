import type { TFunction } from 'i18next';

import { CatalogForbiddenError, CatalogProblemError, CatalogValidationError } from '../domain/errors';

/** What the person reads for a failure of the product form: by field, or for the whole form. */
export function productError(t: TFunction, e: unknown): { field?: string; message: string } {
  if (e instanceof CatalogForbiddenError) return { message: t('catalog.product.errors.forbidden') };
  if (e instanceof CatalogProblemError) {
    if (e.code === 'sku_taken') return { field: 'sku', message: t('catalog.product.errors.sku_taken') };
    if (e.code === 'too_many_products' || e.code === 'version_conflict')
      return { message: t(`catalog.product.errors.${e.code}`) };
  }
  if (e instanceof CatalogValidationError) {
    const f = e.fields[0];
    if (f?.field === 'name') return { field: 'name', message: t('catalog.product.errors.required') };
    if (f?.field === 'price_minor') return { field: 'price', message: t('catalog.product.errors.price') };
    if (f) return { field: f.field, message: t('catalog.product.errors.tooLong') };
  }
  return { message: t('catalog.product.errors.generic') };
}

const ORDER_CODES = ['empty_order', 'invalid_total', 'product_inactive', 'order_closed', 'version_conflict'] as const;
const SEND_CODES = ['reply_window_closed', 'contact_blocked'] as const;

/** What the person reads for a failure of an order. */
export function orderError(t: TFunction, e: unknown): string {
  if (e instanceof CatalogForbiddenError) return t('catalog.editor.errors.forbidden');
  if (e instanceof CatalogProblemError) {
    const order = ORDER_CODES.find((c) => c === e.code);
    if (order) return t(`catalog.editor.errors.${order}`);
    const send = SEND_CODES.find((c) => c === e.code);
    if (send) return t(`catalog.send.errors.${send}`);
  }
  if (e instanceof CatalogValidationError) {
    if (e.fields.some((f) => f.field === 'payment.url')) return t('catalog.editor.errors.url');
    if (e.fields.some((f) => f.field === 'text')) return t('catalog.send.tooLong');
  }
  return t('catalog.editor.errors.generic');
}

export const isConflict = (e: unknown) => e instanceof CatalogProblemError && e.code === 'version_conflict';
