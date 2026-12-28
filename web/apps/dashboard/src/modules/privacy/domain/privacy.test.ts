import { describe, expect, it } from 'vitest';

import { checkCustomRules, redactionLabel } from './privacy';

describe('privacy domain (spec 0066)', () => {
  it('checks the company rules before they are sent', () => {
    expect(
      checkCustomRules([
        { id: '', name: 'Pedido', pattern: 'PED-\\d{6}' },
        { id: '', name: ' ', pattern: 'x' },
        { id: '', name: 'Sin', pattern: '' },
        { id: '', name: 'a'.repeat(61), pattern: 'x' },
        { id: '', name: 'Largo', pattern: 'x'.repeat(301) },
      ]),
    ).toEqual({ 1: 'name_required', 2: 'pattern_required', 3: 'name_too_long', 4: 'pattern_too_long' });
  });

  it('names the kinds a message lists', () => {
    expect(redactionLabel('card')).toEqual({ builtin: 'card' });
    expect(redactionLabel('manual')).toEqual({ builtin: 'manual' });
    expect(redactionLabel('custom:Pedido')).toEqual({ custom: 'Pedido' });
  });
});
