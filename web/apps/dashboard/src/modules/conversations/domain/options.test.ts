import { describe, expect, it } from 'vitest';
import { cleanOptions, foldTitle, optionsLook, optionsProblems, optionsReady } from './options';

const d = (title: string, description = '') => ({ title, description });

describe('options (spec 0062)', () => {
  it('chooses buttons, a list or text', () => {
    expect(optionsLook([d('a'), d('b'), d('c')], true)).toBe('buttons');
    expect(optionsLook([d('a'), d('b'), d('c'), d('d')], true)).toBe('list');
    expect(optionsLook([d('a', 'x')], true)).toBe('list');
    expect(optionsLook([d('a')], false)).toBe('text');
  });

  it('finds empty, long and repeated titles', () => {
    const p = optionsProblems([d('Pagos'), d('págos'), d(''), d('x'.repeat(21)), d('ok', 'y'.repeat(73))]);
    expect(p.items.map((i) => i.title)).toEqual([null, 'duplicate', 'empty', 'too_long', null]);
    expect(p.items[4]?.description).toBe('too_long');
    expect(optionsProblems([]).count).toBe(true);
    expect(foldTitle('  Atención   Técnica ')).toBe('atencion tecnica');
  });

  it('is ready with text and valid options', () => {
    expect(optionsReady('¿Qué necesitas?', [d('Ventas'), d('Pagos')])).toBe(true);
    expect(optionsReady('', [d('Ventas')])).toBe(false);
    expect(optionsReady('x'.repeat(1025), [d('Ventas')])).toBe(false);
    expect(cleanOptions([d(' a ', ' b ')], ' Ver ')).toEqual({ items: [d('a', 'b')], listButton: 'Ver' });
    expect(cleanOptions([d('a')], ' ')).toEqual({ items: [d('a')] });
  });
});
