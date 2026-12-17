import { expect, it } from 'vitest';

import { textOn } from './color';

it('picks a readable text color', () => {
  expect(textOn('#1f6feb')).toBe('#fff');
  expect(textOn('#ffd33d')).toBe('#111');
  expect(textOn('red')).toBe('#fff');
});
