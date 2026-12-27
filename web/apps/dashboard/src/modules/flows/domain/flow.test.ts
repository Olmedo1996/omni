import { describe, expect, it } from 'vitest';

import {
  addNode,
  blankGraph,
  canConnect,
  connect,
  duplicate,
  exits,
  freshId,
  type Graph,
  remove,
  setData,
  splitMinutes,
  validKey,
} from './flow';

const menu = (): Graph => {
  let g = blankGraph();
  g = addNode(g, 'question', { x: 300, y: 0 }).graph;
  g = addNode(g, 'message', { x: 600, y: 0 }).graph;
  return connect(g, 'start', 'next', 'question-1');
};

describe('flows domain (spec 0063)', () => {
  it('gives each block type the exits the server reads', () => {
    expect(exits({ type: 'start', data: {} }).map((e) => e.handle)).toEqual(['next']);
    expect(exits({ type: 'condition', data: {} }).map((e) => e.handle)).toEqual(['yes', 'no']);
    expect(exits({ type: 'ask', data: {} })).toEqual([
      { handle: 'next', required: true },
      { handle: 'invalid', required: false },
      { handle: 'timeout', required: false },
    ]);
    const q = exits({ type: 'question', data: { options: [{ id: 'a', title: 'A' }] } });
    expect(q.map((e) => e.handle)).toEqual(['a', 'other', 'timeout']);
    expect(exits({ type: 'handoff', data: {} })).toEqual([]);
  });

  it('adds blocks with fresh ids and a question with two options', () => {
    const g = menu();
    expect(g.nodes.map((n) => n.id)).toEqual(['start', 'question-1', 'message-1']);
    const options = g.nodes[1]?.data.options ?? [];
    expect(options).toHaveLength(2);
    expect(new Set(options.map((o) => o.id)).size).toBe(2);
    expect(freshId('message', ['message-1', 'message-3'])).toBe('message-2');
  });

  it('keeps one arrow per exit and never goes back to Start', () => {
    let g = menu();
    const opt = g.nodes[1]?.data.options?.[0]?.id ?? '';
    g = connect(g, 'question-1', opt, 'message-1');
    g = connect(g, 'question-1', opt, 'message-1');
    expect(g.edges.filter((e) => e.sourceHandle === opt)).toHaveLength(1);
    expect(canConnect(g, 'message-1', 'next', 'start')).toBe(false);
    expect(canConnect(g, 'message-1', 'next', 'message-1')).toBe(false);
    expect(canConnect(g, 'message-1', 'yes', 'question-1')).toBe(false);
    expect(canConnect(g, 'message-1', 'next', 'question-1')).toBe(true);
  });

  it('drops the arrows of a removed option and of removed blocks, but never removes Start', () => {
    let g = menu();
    const [first, second] = g.nodes[1]?.data.options ?? [];
    g = connect(g, 'question-1', first?.id ?? '', 'message-1');
    g = setData(g, 'question-1', { ...g.nodes[1]?.data, options: second ? [second] : [] });
    expect(g.edges.some((e) => e.sourceHandle === first?.id)).toBe(false);
    g = remove(g, ['start', 'question-1']);
    expect(g.nodes.map((n) => n.id)).toEqual(['start', 'message-1']);
    expect(g.edges).toEqual([]);
  });

  it('duplicates a block with new option ids and without its arrows', () => {
    const g = menu();
    const out = duplicate(g, 'question-1');
    const copy = out?.graph.nodes.find((n) => n.id === out.id);
    expect(copy?.position).toEqual({ x: 340, y: 40 });
    const before = new Set(g.nodes[1]?.data.options?.map((o) => o.id));
    expect(copy?.data.options?.some((o) => before.has(o.id))).toBe(false);
    expect(duplicate(g, 'start')).toBeNull();
  });

  it('reads minutes in the unit a person writes and checks answer keys like the server', () => {
    expect(splitMinutes(1440)).toEqual({ value: 1, unit: 'days' });
    expect(splitMinutes(120)).toEqual({ value: 2, unit: 'hours' });
    expect(splitMinutes(45)).toEqual({ value: 45, unit: 'minutes' });
    expect(validKey('correo')).toBe(true);
    expect(validKey('Correo')).toBe(false);
    expect(validKey('1x')).toBe(false);
  });
});
