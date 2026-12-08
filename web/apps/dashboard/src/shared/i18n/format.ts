// Dates and numbers with Intl, in the active language and the person's time zone (spec 0006 §5.3).
export function formatDateTime(date: Date | string, locale: string, timeZone: string): string {
  const options = { dateStyle: 'medium', timeStyle: 'short' } as const;
  const value = new Date(date);
  try {
    return new Intl.DateTimeFormat(locale, { ...options, timeZone }).format(value);
  } catch {
    // An unknown time zone throws a RangeError.
    return new Intl.DateTimeFormat(locale, { ...options, timeZone: 'UTC' }).format(value);
  }
}

export function formatNumber(value: number, locale: string): string {
  return new Intl.NumberFormat(locale).format(value);
}
