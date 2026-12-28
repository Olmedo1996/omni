import { describe, expect, it } from 'vitest';

import { type Assistant, type AssistantTestTurn, assistantProblems, MAX_TEST_TURNS, NO_ACTIONS, withTurn } from './ai';

const OK: Assistant = {
  enabled: true,
  name: 'Lucía',
  guidelines: '',
  guardrails: '',
  handoffMessage: 'Te paso con una persona.',
  modelId: null,
  maxReplies: 5,
  memorySource: 'none',
  memoryAvoid: '',
  contactAttributes: [],
  actions: NO_ACTIONS,
  configured: true,
  version: 1,
};

describe('AI assistant (spec 0048)', () => {
  it('names the fields the backend would refuse', () => {
    expect(assistantProblems(OK)).toEqual([]);
    expect(
      assistantProblems({ ...OK, name: '  ', handoffMessage: '', maxReplies: 21, guardrails: 'x'.repeat(2001) }),
    ).toEqual(['name', 'guardrails', 'handoffMessage', 'maxReplies']);
    expect(assistantProblems({ ...OK, maxReplies: 0 })).toEqual(['maxReplies']);
  });

  it('keeps the newest turns of the test chat', () => {
    let turns: AssistantTestTurn[] = Array.from({ length: MAX_TEST_TURNS }, (_, i) => ({
      role: 'customer',
      text: `q${i}`,
    }));
    turns = withTurn(turns, { role: 'customer', text: 'last' });
    expect(turns).toHaveLength(MAX_TEST_TURNS);
    expect(turns[0]?.text).toBe('q1');
    expect(turns.at(-1)?.text).toBe('last');
  });
});
