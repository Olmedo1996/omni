import type { TFunction } from 'i18next';

import { RateLimitedError, ReportTimeoutError } from '../../domain/errors';

/** The text of a failed report block, or null without a failure. */
export function errorText(error: unknown, t: TFunction): string | null {
  if (!error) return null;
  if (error instanceof ReportTimeoutError) return t('reports.timeout');
  if (error instanceof RateLimitedError) return t('reports.rateLimited', { seconds: error.retryAfterSeconds });
  return t('reports.error');
}
