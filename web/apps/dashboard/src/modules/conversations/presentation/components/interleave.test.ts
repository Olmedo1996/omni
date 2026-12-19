import { describe, expect, it } from 'vitest';

import type { AutomationLine, Message } from '../../domain/conversation';
import { interleave } from './thread';

const m = (id: string, at: number) => ({ id, createdAt: new Date(at) }) as Message;
const line = (id: string, at: number): AutomationLine => ({ id, rule: 'R', at: new Date(at) });

describe('interleave', () => {
  it('puts each rule line between the messages by time', () => {
    const out = interleave([m('a', 10), m('b', 30)], [line('x', 20), line('y', 40)], false);
    expect(out.map((i) => (i.kind === 'message' ? i.m.id : i.line.id))).toEqual(['a', 'x', 'b', 'y']);
  });

  it('keeps a line older than the loaded page until it is loaded', () => {
    const out = interleave([m('b', 30)], [line('x', 20)], true);
    expect(out.map((i) => (i.kind === 'message' ? i.m.id : i.line.id))).toEqual(['b']);
    expect(interleave([m('b', 30)], [line('x', 20)], false)).toHaveLength(2);
  });
});
