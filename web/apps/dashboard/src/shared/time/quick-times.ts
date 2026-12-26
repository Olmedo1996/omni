// Quick choices of a time ahead (spec 0052 §5.4): "in 1 hour", "tomorrow at 9", "Monday at 9",
// in the browser's local time, where the person is. Pure: the caller passes now.

export type QuickTime = 'in1h' | 'in3h' | 'tomorrow9' | 'monday9';
export const QUICK_TIMES: readonly QuickTime[] = ['in1h', 'in3h', 'tomorrow9', 'monday9'];

function atNine(d: Date): Date {
  const out = new Date(d);
  out.setHours(9, 0, 0, 0);
  return out;
}

/** The time a quick choice means from now. */
export function quickTime(choice: QuickTime, now: Date): Date {
  switch (choice) {
    case 'in1h':
      return new Date(now.getTime() + 3_600_000);
    case 'in3h':
      return new Date(now.getTime() + 3 * 3_600_000);
    case 'tomorrow9': {
      const d = new Date(now);
      d.setDate(d.getDate() + 1);
      return atNine(d);
    }
    case 'monday9': {
      const d = new Date(now);
      // Next Monday, a week ahead when today is Monday.
      const days = (8 - d.getDay()) % 7 || 7;
      d.setDate(d.getDate() + days);
      return atNine(d);
    }
  }
}

/** The value of an <input type="datetime-local"> for a date, in local time. */
export function toLocalInput(d: Date): string {
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
}

/** The date of an <input type="datetime-local"> value, or null when it is empty or broken. */
export function fromLocalInput(v: string): Date | null {
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}/.test(v)) return null;
  const d = new Date(v); // without a zone the browser reads local time
  return Number.isNaN(d.getTime()) ? null : d;
}
