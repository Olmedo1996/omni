import { useTranslation } from 'react-i18next';

import { formatDateTime } from '@/shared/i18n/format';

/** Formats a date in the language of the interface and the time zone of the browser. */
export function useDateText() {
  const { i18n } = useTranslation();
  const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  return (d: Date | string) => formatDateTime(d, i18n.language, timeZone);
}
