import { describe, expect, it } from 'vitest';

import {
  addTag,
  type ConversationSla,
  filterParams,
  lastContactSeq,
  type Message,
  mergeMessages,
  normalizeTag,
  parseTeamScope,
  renderTemplate,
  slaDeadline,
  slaUrgency,
  teamParams,
  teamScopeParam,
  templateReady,
  toneMark,
  windowAt,
} from './conversation';

const msg = (id: string, seq: number, over: Partial<Message> = {}): Message => ({
  id,
  conversationId: 'c',
  format: 'text',
  seq,
  direction: 'incoming',
  kind: 'message',
  body: id,
  senderType: 'contact',
  senderId: null,
  senderLabel: null,
  deliveryStatus: 'none',
  failureCode: null,
  createdAt: new Date(0),
  contentType: 'text',
  templateName: null,
  templateLanguage: null,
  attachments: [],
  mentionIds: [],
  location: null,
  ...over,
});

describe('mergeMessages', () => {
  it('orders by seq and keeps one copy per id, the newer one', () => {
    const a = msg('a', 1);
    const b = msg('b', 2, { deliveryStatus: 'pending' });
    const merged = mergeMessages([b, a], [msg('b', 2, { deliveryStatus: 'sent' }), msg('c', 3)]);
    expect(merged.map((m) => m.id)).toEqual(['a', 'b', 'c']);
    expect(merged[1]?.deliveryStatus).toBe('sent');
  });
});

describe('lastContactSeq', () => {
  it('ignores what the agent wrote', () => {
    expect(lastContactSeq([msg('a', 1), msg('b', 2, { senderType: 'user' }), msg('c', 3)])).toBe(3);
    expect(lastContactSeq([msg('b', 2, { senderType: 'user' })])).toBe(0);
  });
});

describe('filterParams', () => {
  it('maps each filter to the query of the list', () => {
    expect(filterParams('mine')).toEqual({ status: 'open', assignee: 'me' });
    expect(filterParams('unassigned')).toEqual({ status: 'open', assignee: 'unassigned' });
    expect(filterParams('resolved')).toEqual({ status: 'resolved' });
    expect(filterParams('at_risk')).toEqual({ sla: 'at_risk' });
    expect(filterParams('assistant')).toEqual({ assistant: true });
    expect(filterParams('upset')).toEqual({ status: 'open', tone: 'upset' });
  });
});

describe('toneMark (spec 0058 §9)', () => {
  const at = new Date('2026-12-27T10:00:00Z');
  it('marks only what asks for attention, urgent first', () => {
    expect(toneMark({ status: 'open', tone: null })).toBeNull();
    expect(toneMark({ status: 'open' })).toBeNull();
    expect(toneMark({ status: 'open', tone: { value: 'neutral', urgent: false, reason: '', at } })).toBeNull();
    expect(toneMark({ status: 'open', tone: { value: 'positive', urgent: false, reason: '', at } })).toBeNull();
    expect(toneMark({ status: 'open', tone: { value: 'negative', urgent: false, reason: '', at } })).toBe('upset');
    expect(toneMark({ status: 'open', tone: { value: 'negative', urgent: true, reason: '', at } })).toBe('urgent');
    expect(toneMark({ status: 'open', tone: { value: 'neutral', urgent: true, reason: '', at } })).toBe('urgent');
  });
  it('shows nothing once resolved', () => {
    expect(toneMark({ status: 'resolved', tone: { value: 'negative', urgent: true, reason: '', at } })).toBeNull();
  });
});

describe('SLA urgency (spec 0034 §9)', () => {
  const now = new Date('2026-12-20T12:00:00Z');
  const at = (min: number) => new Date(now.getTime() + min * 60_000);
  const sla = (over: Partial<ConversationSla> = {}): ConversationSla => ({
    policyId: 'p',
    policyName: 'Soporte',
    startedAt: at(-60),
    firstResponse: { status: null, dueAt: null },
    nextResponse: { status: null, dueAt: null },
    resolution: { status: null, dueAt: null },
    ...over,
  });

  it('shows nothing without an SLA or with every target met', () => {
    expect(slaUrgency(null, now)).toBeNull();
    expect(slaUrgency(sla({ firstResponse: { status: 'hit', dueAt: null } }), now)).toBeNull();
  });

  it('prefers an overdue target, then a missed one, then the one due soonest', () => {
    const overdue = sla({
      firstResponse: { status: 'running', dueAt: at(-3) },
      resolution: { status: 'missed', dueAt: at(-10) },
    });
    expect(slaUrgency(overdue, now)).toMatchObject({ kind: 'first_response', state: 'overdue' });
    const missed = sla({
      nextResponse: { status: 'missed', dueAt: at(-10) },
      resolution: { status: 'running', dueAt: at(5) },
    });
    expect(slaUrgency(missed, now)).toMatchObject({ kind: 'next_response', state: 'missed' });
    const running = sla({
      firstResponse: { status: 'running', dueAt: at(12) },
      resolution: { status: 'running', dueAt: at(600) },
    });
    expect(slaUrgency(running, now)).toMatchObject({ kind: 'first_response', state: 'soon' });
    expect(slaUrgency(sla({ resolution: { status: 'running', dueAt: at(60) } }), now)?.state).toBe('running');
    expect(slaUrgency(sla({ resolution: { status: 'paused', dueAt: null } }), now)?.state).toBe('paused');
  });

  it('orders the at-risk view by the deadline that comes first', () => {
    expect(slaDeadline(null)).toBe(Number.POSITIVE_INFINITY);
    expect(slaDeadline(sla({ resolution: { status: 'missed', dueAt: at(-5) } }))).toBe(at(-5).getTime());
  });
});

describe('tags', () => {
  it('normalises, avoids repeats and respects the limit', () => {
    expect(normalizeTag('  Facturación ')).toBe('facturación');
    expect(normalizeTag('x'.repeat(50))).toHaveLength(32);
    expect(addTag(['vip'], ' VIP ')).toEqual(['vip']);
    expect(addTag(['vip'], '   ')).toEqual(['vip']);
    expect(addTag(['vip'], 'Nuevo')).toEqual(['vip', 'nuevo']);
    const full = Array.from({ length: 10 }, (_, i) => `t${i}`);
    expect(addTag(full, 'otra')).toEqual(full);
  });
});

describe('team scope (spec 0019)', () => {
  const id = '0193A6A4-0000-7000-8000-0000000000B1';

  it('reads mine, none or a team id from the address, and nothing else', () => {
    expect(parseTeamScope('mine')).toBe('mine');
    expect(parseTeamScope('none')).toBe('none');
    expect(parseTeamScope(id)).toEqual({ teamId: id.toLowerCase() });
    expect(parseTeamScope(undefined)).toBeNull();
    expect(parseTeamScope('../x')).toBeNull();
    expect(parseTeamScope('')).toBeNull();
  });

  it('asks the backend for team or team_id, and writes the address back', () => {
    expect(teamParams(null)).toEqual({});
    expect(teamParams('mine')).toEqual({ team: 'mine' });
    expect(teamParams({ teamId: 'abc' })).toEqual({ team_id: 'abc' });
    expect(teamScopeParam(parseTeamScope('none'))).toBe('none');
    expect(teamScopeParam(null)).toBeUndefined();
  });
});

describe('reply window and templates (spec 0020)', () => {
  const at = (iso: string) => new Date(iso);
  it('closes an open window once its time has passed', () => {
    const w = { state: 'open' as const, closesAt: at('2026-12-14T12:00:00Z') };
    expect(windowAt(w, at('2026-12-14T11:59:59Z'))).toBe('open');
    expect(windowAt(w, at('2026-12-14T12:00:00Z'))).toBe('closed');
    expect(windowAt(undefined, at('2026-12-14T12:00:00Z'))).toBe('none');
    expect(windowAt({ state: 'none', closesAt: null }, at('2026-12-14T12:00:00Z'))).toBe('none');
  });

  it('fills positional and named variables and leaves the missing ones visible', () => {
    expect(renderTemplate('Hola {{1}}, tu pedido {{ 2 }} está listo.', { '1': ' Beto ', '2': '42' })).toBe(
      'Hola Beto, tu pedido 42 está listo.',
    );
    expect(renderTemplate('Hola {{name}}, {{code}}', { name: 'Ana' })).toBe('Hola Ana, {{code}}');
  });

  it('is ready only when every variable has a value within the limit', () => {
    const tpl = { name: 'x', language: 'es', category: 'UTILITY', body: '{{1}} {{2}}', variables: ['1', '2'] };
    expect(templateReady(tpl, { '1': 'a' })).toBe(false);
    expect(templateReady(tpl, { '1': 'a', '2': '   ' })).toBe(false);
    expect(templateReady(tpl, { '1': 'a', '2': 'x'.repeat(1025) })).toBe(false);
    expect(templateReady(tpl, { '1': 'a', '2': 'b' })).toBe(true);
    expect(templateReady({ ...tpl, variables: [] }, {})).toBe(true);
  });
});
