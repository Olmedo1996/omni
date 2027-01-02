import { describe, expect, it } from 'vitest';

import { matchPages, type PalettePage } from './palette';

const page = (label: string): PalettePage => ({ id: label, label, go: () => {} });
const pages = [page('Automatización e IA'), page('Reglas'), page('Datos sensibles'), page('Bandeja')];

describe('the pages of the search box (spec 0087)', () => {
  it('finds a page without accents or case', () => {
    expect(matchPages(pages, 'automatizacion').map((p) => p.label)).toEqual(['Automatización e IA']);
    expect(matchPages(pages, 'DATOS sens').map((p) => p.label)).toEqual(['Datos sensibles']);
  });

  it('shows every page with nothing typed and none when nothing matches', () => {
    expect(matchPages(pages, '  ')).toHaveLength(4);
    expect(matchPages(pages, 'factura')).toHaveLength(0);
  });
});
