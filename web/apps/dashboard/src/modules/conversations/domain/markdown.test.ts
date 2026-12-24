import { describe, expect, it } from 'vitest';

import { parseInline, parseMarkdown, safeHref } from './markdown';

describe('parseInline', () => {
  it('reads bold, italic, strikethrough, code and links', () => {
    expect(parseInline('**hola** *mundo* ~~no~~ `x` [ver](https://ejemplo.com/a)')).toEqual([
      { t: 'strong', c: [{ t: 'text', v: 'hola' }] },
      { t: 'text', v: ' ' },
      { t: 'em', c: [{ t: 'text', v: 'mundo' }] },
      { t: 'text', v: ' ' },
      { t: 'del', c: [{ t: 'text', v: 'no' }] },
      { t: 'text', v: ' ' },
      { t: 'code', v: 'x' },
      { t: 'text', v: ' ' },
      { t: 'link', href: 'https://ejemplo.com/a', c: [{ t: 'text', v: 'ver' }] },
    ]);
  });

  it('keeps line breaks, escapes and words with underscores', () => {
    expect(parseInline('uno\ndos \\*no\\* snake_case_name')).toEqual([
      { t: 'text', v: 'uno' },
      { t: 'br' },
      { t: 'text', v: 'dos *no* snake_case_name' },
    ]);
  });

  it('never links an unsafe address', () => {
    const [node] = parseInline('[x](javascript:alert(1))');
    expect(node?.t).not.toBe('link');
  });
});

describe('parseMarkdown', () => {
  it('reads paragraphs, lists and code blocks', () => {
    const blocks = parseMarkdown('Hola\nsegunda\n\n- uno\n- dos\n\n3. tres\n4. cuatro\n\n```\n**no**\n```');
    expect(blocks.map((b) => b.t)).toEqual(['p', 'ul', 'ol', 'pre']);
    expect(blocks[2]).toMatchObject({ t: 'ol', start: 3 });
    expect(blocks[3]).toEqual({ t: 'pre', v: '**no**' });
  });
});

describe('safeHref', () => {
  it('allows web, mail and phone links only', () => {
    expect(safeHref('https://a.test/x')).toBe('https://a.test/x');
    expect(safeHref('mailto:ana@a.test')).toBe('mailto:ana@a.test');
    expect(safeHref('tel:+541155550000')).toBe('tel:+541155550000');
    expect(safeHref('javascript:alert(1)')).toBeNull();
    expect(safeHref('/relativo')).toBeNull();
  });
});
