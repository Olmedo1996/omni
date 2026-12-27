import type { TFunction } from 'i18next';

import { formatMoney } from '../../domain/deal';
import {
  DealConflictError,
  DealForbiddenError,
  DealNotFoundError,
  DealValidationError,
  StageNotEmptyError,
} from '../../domain/errors';

/** A day (YYYY-MM-DD) as the person reads it, without shifting it by the time zone. */
export function dayText(day: string, locale: string): string {
  const [y, m, d] = day.split('-').map(Number);
  if (!y || !m || !d) return day;
  return new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeZone: 'UTC' }).format(
    new Date(Date.UTC(y, m - 1, d)),
  );
}

export const money = (cents: number, currency: string, locale: string) => formatMoney(cents, currency, locale);

/** The initials of a person for the owner's avatar. */
export function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  const first = parts[0] ?? '?';
  const last = parts[parts.length - 1] ?? '';
  return (parts.length > 1 ? `${first[0] ?? ''}${last[0] ?? ''}` : first.slice(0, 2)).toUpperCase();
}

/** The message of a failed save of a deal, field by field where the server said which. */
export function dealErrors(t: TFunction, e: unknown): { form?: string; fields: Record<string, string> } {
  if (e instanceof DealValidationError) {
    const fields: Record<string, string> = {};
    const has = (f: string) => e.code(f) !== null;
    if (has('title')) fields.title = t('deals.errors.titleRequired');
    if (has('amount_cents')) fields.amount = t('deals.errors.amount');
    if (has('contact_id') || has('conversation_id')) fields.contact = t('deals.errors.contact');
    if (has('notes')) fields.notes = t('deals.errors.notesLong');
    if (has('owner_id')) fields.owner = t('deals.errors.owner');
    if (has('stage_id') || has('pipeline_id')) fields.stage = t('deals.errors.stage');
    return Object.keys(fields).length > 0 ? { fields } : { form: t('deals.errors.save'), fields };
  }
  if (e instanceof DealConflictError) return { form: t('deals.conflict'), fields: {} };
  if (e instanceof DealForbiddenError) return { form: t('deals.errors.forbidden'), fields: {} };
  if (e instanceof DealNotFoundError) return { form: t('deals.sheet.notFound'), fields: {} };
  return { form: t('deals.errors.save'), fields: {} };
}

/** The message of a failed save of a pipeline or its stages. */
export function pipelineError(t: TFunction, e: unknown): string {
  if (e instanceof StageNotEmptyError) return t('deals.settings.notEmpty');
  if (e instanceof DealConflictError) return t('deals.settings.conflict');
  if (e instanceof DealValidationError) {
    if (e.code('name') !== null) return t('deals.settings.nameRequired');
    if (e.code('currency') !== null) return t('deals.settings.currencyInvalid');
    if (e.code('stages') !== null) return t('deals.settings.problems.closing');
  }
  return t('deals.settings.error');
}
