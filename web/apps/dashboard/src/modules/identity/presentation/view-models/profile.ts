// Pure helpers of the profile page (no React).

import type { Session } from '../../domain/session';

/** IANA time zones of the browser, with `current` included even if the browser does not list it. */
export function timeZoneOptions(
  current: string,
  supported: () => string[] = () => Intl.supportedValuesOf('timeZone'),
): string[] {
  let zones: string[];
  try {
    zones = supported();
  } catch {
    zones = [];
  }
  const all = new Set(['UTC', ...zones]);
  all.add(current);
  return [...all].sort((a, b) => (a === 'UTC' ? -1 : b === 'UTC' ? 1 : a.localeCompare(b)));
}

export interface SessionRow {
  id: string;
  current: boolean;
  /** "Firefox en Linux"-like text; the raw user agent when it cannot be shortened. */
  device: string;
  /** "Última actividad: …" in the user's time zone. */
  detail: string;
}

const BROWSERS: [RegExp, string][] = [
  [/Edg\//, 'Edge'],
  [/OPR\//, 'Opera'],
  [/Firefox\//, 'Firefox'],
  [/Chrome\//, 'Chrome'],
  [/Safari\//, 'Safari'],
];
const SYSTEMS: [RegExp, string][] = [
  [/Android/, 'Android'],
  [/iPhone|iPad/, 'iOS'],
  [/Windows/, 'Windows'],
  [/Mac OS X|Macintosh/, 'macOS'],
  [/Linux/, 'Linux'],
];

export function describeDevice(userAgent: string | undefined): string {
  if (!userAgent) return 'Dispositivo desconocido';
  const browser = BROWSERS.find(([re]) => re.test(userAgent))?.[1];
  const system = SYSTEMS.find(([re]) => re.test(userAgent))?.[1];
  if (browser && system) return `${browser} en ${system}`;
  return browser ?? system ?? userAgent;
}

export function toSessionRows(sessions: Session[], timeZone: string): SessionRow[] {
  let fmt: Intl.DateTimeFormat;
  try {
    fmt = new Intl.DateTimeFormat('es', { dateStyle: 'medium', timeStyle: 'short', timeZone });
  } catch {
    fmt = new Intl.DateTimeFormat('es', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'UTC' });
  }
  return sessions.map((s) => ({
    id: s.id,
    current: s.current,
    device: describeDevice(s.userAgent),
    detail: [s.ip, `Última actividad: ${fmt.format(s.lastSeenAt)}`].filter(Boolean).join(' · '),
  }));
}
