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

/** A file size the way people read it: 820 B, 34 KB, 2.5 MB. */
export function formatBytes(bytes: number, locale: string): string {
  const MB = 1024 * 1024;
  const [value, unit] =
    bytes >= MB ? [bytes / MB, 'megabyte'] : bytes >= 1024 ? [bytes / 1024, 'kilobyte'] : [bytes, 'byte'];
  return new Intl.NumberFormat(locale, {
    style: 'unit',
    unit,
    unitDisplay: 'short',
    maximumFractionDigits: value < 10 && unit !== 'byte' ? 1 : 0,
  }).format(value);
}
