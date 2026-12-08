import { describe, expect, it } from 'vitest';

import { describeDevice, timeZoneOptions, toSessionRows } from './profile';

describe('timeZoneOptions', () => {
  it('puts UTC first and keeps the current zone even if unsupported', () => {
    expect(timeZoneOptions('Mars/Base', () => ['Europe/Madrid', 'America/Bogota'])).toEqual([
      'UTC',
      'America/Bogota',
      'Europe/Madrid',
      'Mars/Base',
    ]);
  });

  it('survives a browser without Intl.supportedValuesOf', () => {
    expect(
      timeZoneOptions('Europe/Madrid', () => {
        throw new TypeError('not supported');
      }),
    ).toEqual(['UTC', 'Europe/Madrid']);
  });
});

describe('sessions', () => {
  it('tells browser and system apart', () => {
    expect(describeDevice('Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0')).toEqual({
      browser: 'Firefox',
      system: 'Linux',
    });
    expect(describeDevice(undefined)).toEqual({});
    expect(describeDevice('curl/8.0')).toEqual({ userAgent: 'curl/8.0' });
  });

  it.each([
    ['es', '7 dic 2026, 0:30'],
    ['en', 'Dec 7, 2026, 12:30 AM'],
  ])('formats the last activity in %s and the user time zone', (locale, expected) => {
    const [row] = toSessionRows(
      [
        {
          id: 's1',
          ip: '203.0.113.7',
          createdAt: new Date('2026-12-01T00:00:00Z'),
          lastSeenAt: new Date('2026-12-06T23:30:00Z'),
          current: true,
        },
      ],
      locale,
      'Europe/Madrid',
    );
    expect(row).toMatchObject({ id: 's1', current: true, ip: '203.0.113.7' });
    expect(row?.lastActivity.replace(/\s/g, ' ')).toBe(expected);
  });
});
