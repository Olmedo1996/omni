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
  it('names browser and system', () => {
    expect(describeDevice('Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0')).toBe(
      'Firefox en Linux',
    );
    expect(describeDevice(undefined)).toBe('Dispositivo desconocido');
    expect(describeDevice('curl/8.0')).toBe('curl/8.0');
  });

  it('formats the last activity in the user time zone', () => {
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
      'Europe/Madrid',
    );
    expect(row).toMatchObject({ id: 's1', current: true });
    expect(row?.detail).toMatch(/^203\.0\.113\.7 · Última actividad: 7 dic 2026, 0:30$/);
  });
});
