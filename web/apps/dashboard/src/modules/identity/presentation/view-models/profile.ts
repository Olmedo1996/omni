// Pure helpers of the profile page (no React).

import { formatDateTime } from '@/shared/i18n/format';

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

/** What can be told from a user agent; the component words it in the active language. */
export interface Device {
  browser?: string;
  system?: string;
  /** The raw user agent, when neither of the two is recognised. */
  userAgent?: string;
}

export interface SessionRow {
  id: string;
  current: boolean;
  device: Device;
  ip?: string;
  /** Already formatted in the active language and the person's time zone. */
  lastActivity: string;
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

export function describeDevice(userAgent: string | undefined): Device {
  if (!userAgent) return {};
  const browser = BROWSERS.find(([re]) => re.test(userAgent))?.[1];
  const system = SYSTEMS.find(([re]) => re.test(userAgent))?.[1];
  return browser || system ? { browser, system } : { userAgent };
}

export function toSessionRows(sessions: Session[], locale: string, timeZone: string): SessionRow[] {
  return sessions.map((s) => ({
    id: s.id,
    current: s.current,
    device: describeDevice(s.userAgent),
    ip: s.ip,
    lastActivity: formatDateTime(s.lastSeenAt, locale, timeZone),
  }));
}
