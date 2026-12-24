import { describe, expect, it } from 'vitest';

import { insertLink, shortcutMark, toggleList, toggleMark } from './format';

const apply = (v: string, e: ReturnType<typeof toggleMark>) => v.slice(0, e.start) + e.text + v.slice(e.end);

describe('toggleMark', () => {
  it('wraps the selection and keeps spaces outside', () => {
    const e = toggleMark('di hola ya', 3, 8, 'bold');
    expect(apply('di hola ya', e)).toBe('di **hola** ya');
    expect('di **hola** ya'.slice(e.selStart, e.selEnd)).toBe('hola');
  });

  it('takes the marks off when they are there, inside or around the selection', () => {
    expect(apply('**hola**', toggleMark('**hola**', 0, 8, 'bold'))).toBe('hola');
    expect(apply('x **hola** y', toggleMark('x **hola** y', 4, 8, 'bold'))).toBe('x hola y');
  });

  it('puts the caret between the marks with nothing selected', () => {
    const e = toggleMark('ab', 1, 1, 'italic');
    expect(apply('ab', e)).toBe('a__b');
    expect(e.selStart).toBe(2);
  });
});

describe('toggleList', () => {
  it('makes and unmakes a list of the touched lines', () => {
    const v = 'uno\ndos\ntres';
    const e = toggleList(v, 0, 5, false);
    const listed = apply(v, e);
    expect(listed).toBe('- uno\n- dos\ntres');
    expect(apply(listed, toggleList(listed, 0, 8, false))).toBe('uno\ndos\ntres');
    expect(apply(v, toggleList(v, 0, v.length, true))).toBe('1. uno\n2. dos\n3. tres');
  });
});

describe('insertLink and shortcuts', () => {
  it('links the selection or the address', () => {
    expect(apply('ver acá', insertLink('ver acá', 4, 7, 'https://a.test'))).toBe('ver [acá](https://a.test)');
    expect(apply('', insertLink('', 0, 0, 'https://a.test'))).toBe('[https://a.test](https://a.test)');
  });

  it('maps the keys of spec 0039', () => {
    expect(shortcutMark('b', false)).toBe('bold');
    expect(shortcutMark('I', false)).toBe('italic');
    expect(shortcutMark('k', false)).toBe('link');
    expect(shortcutMark('X', true)).toBe('strike');
    expect(shortcutMark('x', false)).toBeNull();
  });
});
