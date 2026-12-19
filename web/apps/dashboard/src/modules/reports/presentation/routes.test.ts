import { describe, expect, it } from 'vitest';

import { meParams, presetOf, reportParams } from './routes';

describe('reports address (spec 0033)', () => {
  it('reads the range as the number of days, by hand or from the router', () => {
    expect(reportParams.parse({ range: 7 }).range).toBe(7);
    expect(reportParams.parse({ range: '90' }).range).toBe(90);
    expect(meParams.parse({ range: 365 }).range).toBe(365);
  });

  it('drops a range that is not offered', () => {
    expect(reportParams.parse({ range: 5 }).range).toBeUndefined();
    expect(reportParams.parse({ range: 'x' }).range).toBeUndefined();
    expect(presetOf(undefined)).toBe('30');
    expect(presetOf(7)).toBe('7');
  });
});
