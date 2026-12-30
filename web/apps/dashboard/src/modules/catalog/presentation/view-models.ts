import type { TFunction } from 'i18next';

import { LINK_PLACEHOLDER } from '../domain/catalog';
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

const ORDER_CODES = [
  'empty_order',
  'invalid_total',
  'product_inactive',
  'order_closed',
  'version_conflict',
  'no_link_placeholder',
  'provider_not_connected',
  'provider_rejected',
  'provider_unavailable',
  'provider_currency',
  'provider_needs_email',
] as const;
const SEND_CODES = ['reply_window_closed', 'contact_blocked'] as const;

/** What the person reads for a failure of an order. */
export function orderError(t: TFunction, e: unknown): string {
  if (e instanceof CatalogForbiddenError) return t('catalog.editor.errors.forbidden');
  if (e instanceof CatalogProblemError) {
    const order = ORDER_CODES.find((c) => c === e.code);
    if (order) return t(`catalog.editor.errors.${order}`, { placeholder: LINK_PLACEHOLDER });
    const send = SEND_CODES.find((c) => c === e.code);
    if (send) return t(`catalog.send.errors.${send}`);
  }
  if (e instanceof CatalogValidationError) {
    if (e.fields.some((f) => f.field === 'payment.url')) return t('catalog.editor.errors.url');
    if (e.fields.some((f) => f.field === 'text')) return t('catalog.send.tooLong');
  }
  return t('catalog.editor.errors.generic');
}

/** What the person reads for a failure of a provider's settings. */
export function providerError(t: TFunction, e: unknown): { field?: 'secret' | 'webhookSecret'; message: string } {
  if (e instanceof CatalogForbiddenError) return { message: t('catalog.providers.errors.forbidden') };
  if (e instanceof CatalogProblemError) {
    if (e.code === 'provider_rejected') return { field: 'secret', message: t('catalog.providers.errors.rejected') };
    if (e.code === 'provider_unavailable' || e.code === 'version_conflict')
      return { message: t(`catalog.providers.errors.${e.code}`) };
  }
  if (e instanceof CatalogValidationError) {
    const f = e.fields[0];
    const field = f?.field === 'webhook_secret' ? 'webhookSecret' : 'secret';
    if (f?.code === 'required') return { field, message: t('catalog.providers.errors.required') };
    if (f) return { field, message: t('catalog.providers.errors.invalid') };
  }
  return { message: t('catalog.providers.errors.generic') };
}

export const isConflict = (e: unknown) => e instanceof CatalogProblemError && e.code === 'version_conflict';
