import { describe, expect, it } from 'vitest';

import { checkPolicy, fromUnits, hitRate, type PolicyFields, toCSV, toUnits } from './sla';

const fields = (t: Partial<PolicyFields['targets']>, name = 'Soporte'): PolicyFields => ({
  name,
  description: '',
  targets: { firstResponse: null, nextResponse: null, resolution: null, ...t },
  businessHours: false,
});

describe('SLA policies (spec 0034 §5.2)', () => {
  it('shows hours when they divide evenly and minutes otherwise', () => {
    expect(toUnits(7200)).toEqual({ value: 2, unit: 'hours' });
    expect(toUnits(900)).toEqual({ value: 15, unit: 'minutes' });
    expect(toUnits(5400)).toEqual({ value: 90, unit: 'minutes' });
  });

  it('reads a value in minutes or hours, and nothing for an empty or invalid one', () => {
    expect(fromUnits('15', 'minutes')).toBe(900);
    expect(fromUnits('1,5', 'hours')).toBe(5400);
    expect(fromUnits('', 'minutes')).toBeNull();
    expect(fromUnits('-3', 'minutes')).toBeNull();
    expect(fromUnits('abc', 'hours')).toBeNull();
  });

  it('asks for a name and at least one target between a minute and 30 days', () => {
    expect(checkPolicy(fields({ firstResponse: 900 }))).toEqual({});
    expect(checkPolicy(fields({}))).toEqual({ targets: 'required' });
    expect(checkPolicy(fields({ resolution: 30 }, ' '))).toEqual({ name: 'required', resolution_seconds: 'invalid' });
    expect(checkPolicy(fields({ nextResponse: 31 * 24 * 3600 }))).toEqual({ next_response_seconds: 'invalid' });
  });

  it('counts the hit rate over finished cycles only (§5.8)', () => {
    const base = { conversations: 3, misses: 1, items: [] };
    expect(hitRate({ ...base, cycles: 0, hit: 0, missed: 0 })).toBeNull();
    expect(hitRate({ ...base, cycles: 4, hit: 3, missed: 1 })).toBe(0.75);
  });

  it('writes a CSV a spreadsheet does not run as a formula', () => {
    expect(toCSV(['a', 'b'], [['=SUM(1)', 'x, y']])).toBe('a,b\r\n\'=SUM(1),"x, y"\r\n');
  });
});
