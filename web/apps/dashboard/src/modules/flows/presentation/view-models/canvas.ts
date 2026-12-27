// Pure helpers of the builder: what each block shows and how Probar's answers read.
import {
  exits,
  type FlowNode,
  type Graph,
  hasEntry,
  type Problem,
  type TestEffect,
  type TestResult,
} from '../../domain/flow';

/** The exits of a block with the arrows they already have. */
export function exitsWithArrows(graph: Graph, node: FlowNode) {
  return exits(node).map((e) => ({
    ...e,
    connected: graph.edges.some((x) => x.source === node.id && x.sourceHandle === e.handle),
  }));
}

/** Whether the block takes arrows in. */
export const takesArrows = (node: FlowNode) => hasEntry(node.type);

/** The problems of the draft, grouped by block, with those of the flow under ''. */
export function problemsByBlock(problems: readonly Problem[]): Map<string, Problem[]> {
  const out = new Map<string, Problem[]>();
  for (const p of problems) {
    const k = p.nodeId ?? '';
    out.set(k, [...(out.get(k) ?? []), p]);
  }
  return out;
}

export type TestLine =
  | { kind: 'bot'; text: string; options: { id: string; title: string }[] }
  | { kind: 'effect'; effect: TestEffect }
  | { kind: 'state'; state: 'completed' | 'handed_off' | 'stopped' | 'failed'; reason: string };

/** What one step of Probar adds to the chat, in order: messages, then effects, then the end. */
export function testLines(r: TestResult): TestLine[] {
  const lines: TestLine[] = [
    ...r.messages.map((m) => ({ kind: 'bot' as const, text: m.text, options: m.options })),
    ...r.effects.map((effect) => ({ kind: 'effect' as const, effect })),
  ];
  const state = r.run.state ?? 'active';
  if (state !== 'active') lines.push({ kind: 'state', state, reason: r.run.reason ?? '' });
  return lines;
}

/** Whether the test run waits for the contact's answer (not a wait block or a condition). */
export function waitsForAnswer(graph: Graph, r: TestResult): boolean {
  if (r.askCondition || r.run.state !== 'active' || !r.run.waiting) return false;
  const node = graph.nodes.find((n) => n.id === r.run.nodeId);
  return node?.type === 'question' || node?.type === 'ask';
}
