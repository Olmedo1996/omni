const UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ['day', 86_400_000],
  ['hour', 3_600_000],
  ['minute', 60_000],
];

/**
 * How long ago, in one short unit ("3 h", "20 d"), like the age column of a help desk list.
 * Under a minute it is "now". `locale` is the language of the interface.
 */
export function ageText(date: Date, now: Date, locale: string): string {
  const elapsed = Math.max(0, now.getTime() - date.getTime());
  const formatter = new Intl.RelativeTimeFormat(locale, { style: 'narrow', numeric: 'auto' });
  for (const [unit, ms] of UNITS) {
    if (elapsed >= ms) return formatter.format(-Math.floor(elapsed / ms), unit);
  }
  return formatter.format(0, 'second');
}
