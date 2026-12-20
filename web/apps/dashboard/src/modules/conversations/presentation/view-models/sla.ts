import type { TFunction } from 'i18next';
import { useEffect, useState } from 'react';

/** «12 min», «3 h», «2 días»: rounded up below an hour, down above it (spec 0034 §9). */
export function slaDuration(t: TFunction, ms: number): string {
  const minutes = Math.max(1, Math.ceil(ms / 60_000));
  if (minutes < 60) return t('sla.duration.minutes', { count: minutes });
  const hours = Math.floor(minutes / 60);
  if (hours < 48) return t('sla.duration.hours', { count: hours });
  return t('sla.duration.days', { count: Math.floor(hours / 24) });
}

/** The time now, renewed every minute: the chips count down without asking the server. */
export function useMinuteClock(): Date {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const id = window.setInterval(() => setNow(new Date()), 60_000);
    return () => window.clearInterval(id);
  }, []);
  return now;
}
