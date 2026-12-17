import { QueryClient } from '@tanstack/react-query';
import { describe, expect, it } from 'vitest';

import { heardTyping, VISITOR_TYPING_FOR, visitorTyping } from './typing';

const C = '0193a6a4-0000-7000-8000-000000000001';
const frame = (f: object) => JSON.stringify({ v: 1, type: 'conversation.typing', conversation_id: C, ...f });

describe('visitorTyping', () => {
  it('reads the visitor starting and stopping', () => {
    expect(visitorTyping(frame({ actor: 'visitor', typing: true }))).toEqual({ conversationId: C, typing: true });
    expect(visitorTyping(frame({ actor: 'visitor', typing: false }))).toEqual({ conversationId: C, typing: false });
  });

  it('ignores agents, other events, other versions and bad JSON', () => {
    expect(visitorTyping(frame({ actor: 'agent', typing: true }))).toBeNull();
    expect(visitorTyping(JSON.stringify({ v: 1, type: 'message.created', conversation_id: C }))).toBeNull();
    expect(
      visitorTyping(JSON.stringify({ v: 2, type: 'conversation.typing', conversation_id: C, actor: 'visitor' })),
    ).toBeNull();
    expect(visitorTyping('nope')).toBeNull();
  });
});

describe('heardTyping', () => {
  it('keeps "typing" for a while and clears it when the visitor stops', () => {
    const qc = new QueryClient();
    heardTyping(qc, { conversationId: C, typing: true }, 1000);
    expect(qc.getQueryData(['visitor-typing', C])).toBe(1000 + VISITOR_TYPING_FOR);
    heardTyping(qc, { conversationId: C, typing: false }, 2000);
    expect(qc.getQueryData(['visitor-typing', C])).toBe(0);
  });
});
