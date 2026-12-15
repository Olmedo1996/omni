import { describe, expect, it } from 'vitest';

import {
  afterResult,
  type BulkItem,
  EMPTY_SELECTION,
  keepVisible,
  leavesList,
  MAX_BULK,
  nextOpen,
  parseTags,
  selectLoaded,
  selectRange,
  summarize,
  toggle,
} from './bulk';

const list = ['a', 'b', 'c', 'd', 'e'];
const item = (conversationId: string, outcome: BulkItem['outcome']): BulkItem => ({
  conversationId,
  outcome,
  reason: outcome === 'failed' ? 'not_owner' : null,
  detail: null,
});

describe('selection', () => {
  it('marks and unmarks one, keeping the order of the marks', () => {
    let s = toggle(EMPTY_SELECTION, 'c');
    s = toggle(s, 'a');
    expect(s).toEqual({ ids: ['c', 'a'], anchor: 'a' });
    expect(toggle(s, 'c').ids).toEqual(['a']);
  });

  it('marks the range between the anchor and the click, in either direction, keeping earlier marks', () => {
    const s = toggle(toggle(EMPTY_SELECTION, 'e'), 'b');
    expect(selectRange(s, list, 'd').ids).toEqual(['e', 'b', 'c', 'd']);
    expect(selectRange(toggle(EMPTY_SELECTION, 'd'), list, 'b').ids).toEqual(['d', 'b', 'c']);
  });

  it('marks only the clicked one without an anchor in the list', () => {
    expect(selectRange(EMPTY_SELECTION, list, 'c')).toEqual({ ids: ['c'], anchor: 'c' });
    expect(selectRange({ ids: ['z'], anchor: 'z' }, list, 'b').ids).toEqual(['z', 'b']);
  });

  it('never goes past the maximum', () => {
    const many = Array.from({ length: 150 }, (_, i) => `c${i}`);
    expect(selectLoaded(many).ids).toHaveLength(MAX_BULK);
    expect(selectRange(toggle(EMPTY_SELECTION, 'c0'), many, 'c149').ids).toHaveLength(MAX_BULK);
    const full = selectLoaded(many);
    expect(toggle(full, 'c120')).toBe(full);
  });

  it('drops what the list no longer shows', () => {
    const s = { ids: ['a', 'x', 'c'], anchor: 'x' };
    expect(keepVisible(s, list)).toEqual({ ids: ['a', 'c'], anchor: null });
    const same = { ids: ['a'], anchor: 'a' };
    expect(keepVisible(same, list)).toBe(same);
  });

  it('keeps the failed and the not processed after a result', () => {
    const items = [item('a', 'changed'), item('b', 'failed'), item('c', 'unchanged'), item('d', 'not_processed')];
    expect(afterResult(items).ids).toEqual(['b', 'd']);
    expect(summarize(items)).toEqual({ changed: 1, unchanged: 1, failed: 1, notProcessed: 1 });
  });
});

describe('next conversation', () => {
  it('opens the next one, else the previous one, else nothing', () => {
    expect(nextOpen(list, 'b')).toBe('c');
    expect(nextOpen(list, 'e')).toBe('d');
    expect(nextOpen(['a'], 'a')).toBeNull();
  });

  it('skips the ones that left the list with it', () => {
    expect(nextOpen(list, 'b', new Set(['c', 'd']))).toBe('e');
    expect(nextOpen(list, 'e', new Set(['d', 'c']))).toBe('b');
    expect(nextOpen(list, 'zz', new Set(['a']))).toBe('b');
  });

  it('knows which actions take a conversation out of the filtered list', () => {
    expect(leavesList('resolve', 'open')).toBe(true);
    expect(leavesList('resolve', 'resolved')).toBe(false);
    expect(leavesList('reopen', 'resolved')).toBe(true);
    expect(leavesList('assign', 'mine')).toBe(false);
  });
});

describe('parseTags', () => {
  it('splits by commas, trims and drops repeats', () => {
    expect(parseTags(' vip, envío ,vip,')).toEqual(['vip', 'envío']);
  });
  it('refuses none, more than 10 or one too long', () => {
    expect(parseTags(' , ')).toBeNull();
    expect(parseTags(Array.from({ length: 11 }, (_, i) => `t${i}`).join(','))).toBeNull();
    expect(parseTags('x'.repeat(33))).toBeNull();
  });
});
