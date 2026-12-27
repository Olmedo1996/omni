import { describe, expect, it } from 'vitest';

import {
  applyMove,
  type Board,
  type Deal,
  isOverdue,
  moveStage,
  neighboursAt,
  nextStage,
  parseAmount,
  type Stage,
  sortDeals,
  stagesProblem,
} from './deal';

const stage = (id: string, kind: Stage['kind'] = 'open', probability = 50): Stage => ({
  id,
  name: id,
  kind,
  probability,
  position: 0,
});

const deal = (id: string, stageId = 's1', over: Partial<Deal> = {}): Deal => ({
  id,
  pipelineId: 'p',
  stageId,
  title: id,
  contactId: 'c',
  contactName: 'Ana',
  conversationId: null,
  ownerId: null,
  ownerName: '',
  amountCents: 10_000,
  expectedCloseOn: null,
  notes: '',
  status: 'open',
  lostReason: null,
  closedAt: null,
  version: 1,
  createdAt: new Date(0),
  updatedAt: new Date(0),
  ...over,
});

describe('parseAmount', () => {
  it('reads the usual ways of typing an amount', () => {
    expect(parseAmount('1500')).toBe(150_000);
    expect(parseAmount('1500,5')).toBe(150_050);
    expect(parseAmount('1.500,50')).toBe(150_050);
    expect(parseAmount('1,500.50')).toBe(150_050);
    expect(parseAmount('1.500')).toBe(150_000);
    expect(parseAmount(' 2 000 ')).toBe(200_000);
    expect(parseAmount('')).toBe(0);
  });

  it('refuses what is not an amount', () => {
    expect(parseAmount('-5')).toBeNull();
    expect(parseAmount('abc')).toBeNull();
    expect(parseAmount('1e5')).toBeNull();
    expect(parseAmount('999999999999999')).toBeNull();
  });
});

describe('the board', () => {
  it('gives the neighbours of a dropped card without counting the card', () => {
    const column = [deal('a'), deal('b'), deal('c')];
    expect(neighboursAt(column, 'x', 0)).toEqual({ beforeId: undefined, afterId: 'a' });
    expect(neighboursAt(column, 'x', 2)).toEqual({ beforeId: 'b', afterId: 'c' });
    expect(neighboursAt(column, 'x', 9)).toEqual({ beforeId: 'c', afterId: undefined });
    expect(neighboursAt(column, 'a', 1)).toEqual({ beforeId: 'b', afterId: 'c' });
  });

  it('finds the stage at each side', () => {
    const stages = [stage('s1'), stage('s2'), stage('w', 'won')];
    expect(nextStage(stages, 's1', 1)?.id).toBe('s2');
    expect(nextStage(stages, 's1', -1)).toBeNull();
    expect(nextStage(stages, 'w', 1)).toBeNull();
  });

  it('moves a card with its totals until the server answers', () => {
    const board: Board = {
      pipeline: { id: 'p', name: 'Ventas', currency: 'USD', isDefault: true, archived: false, version: 1, stages: [] },
      columns: [
        {
          stage: stage('s1', 'open', 10),
          count: 2,
          amountCents: 30_000,
          weightedCents: 3_000,
          deals: [deal('a'), deal('b', 's1', { amountCents: 20_000 })],
          more: false,
        },
        {
          stage: stage('s2', 'open', 50),
          count: 1,
          amountCents: 10_000,
          weightedCents: 5_000,
          deals: [deal('c', 's2')],
          more: false,
        },
      ],
    };
    const after = applyMove(board, 'b', 's2', 0);
    expect(after.columns[0]?.deals.map((d) => d.id)).toEqual(['a']);
    expect(after.columns[0]).toMatchObject({ count: 1, amountCents: 10_000, weightedCents: 1_000 });
    expect(after.columns[1]?.deals.map((d) => d.id)).toEqual(['b', 'c']);
    expect(after.columns[1]).toMatchObject({ count: 2, amountCents: 30_000, weightedCents: 15_000 });
    expect(applyMove(board, 'nope', 's2', 0)).toBe(board);
  });

  it('marks as overdue only an open deal whose day passed', () => {
    expect(isOverdue({ status: 'open', expectedCloseOn: '2027-01-01' }, '2027-01-02')).toBe(true);
    expect(isOverdue({ status: 'open', expectedCloseOn: '2027-01-02' }, '2027-01-02')).toBe(false);
    expect(isOverdue({ status: 'won', expectedCloseOn: '2027-01-01' }, '2027-01-02')).toBe(false);
    expect(isOverdue({ status: 'open', expectedCloseOn: null }, '2027-01-02')).toBe(false);
  });

  it('lists the open deals first, then the newest closed', () => {
    const list = sortDeals([
      deal('old', 'w', { status: 'won', updatedAt: new Date(1) }),
      deal('new', 'w', { status: 'lost', updatedAt: new Date(5) }),
      deal('open', 's1', { updatedAt: new Date(0) }),
    ]);
    expect(list.map((d) => d.id)).toEqual(['open', 'new', 'old']);
  });
});

describe('the stages of a pipeline', () => {
  const ok = [
    { name: 'Nuevo', kind: 'open' as const, probability: 10 },
    { name: 'Propuesta', kind: 'open' as const, probability: 50 },
    { name: 'Ganada', kind: 'won' as const, probability: 100 },
    { name: 'Perdida', kind: 'lost' as const, probability: 0 },
  ];

  it('accepts open stages followed by won and lost', () => {
    expect(stagesProblem(ok)).toBeNull();
  });

  it('says what is wrong', () => {
    expect(stagesProblem(ok.slice(0, 1))).toBe('count');
    expect(stagesProblem([{ ...ok[0], name: ' ' }, ...ok.slice(1)] as typeof ok)).toBe('name');
    expect(stagesProblem([ok[0], ok[3], ok[2]] as typeof ok)).toBe('closing');
    expect(stagesProblem([{ ...ok[0], probability: 120 }, ...ok.slice(1)] as typeof ok)).toBe('probability');
  });

  it('orders only among the open stages', () => {
    expect(moveStage(ok, 0, 1).map((s) => s.name)).toEqual(['Propuesta', 'Nuevo', 'Ganada', 'Perdida']);
    expect(moveStage(ok, 1, 1).map((s) => s.name)).toEqual(['Nuevo', 'Propuesta', 'Ganada', 'Perdida']);
  });
});
