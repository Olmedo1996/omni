import { describe, expect, it } from 'vitest';

import {
  agentActions,
  budgetShare,
  makesEmbeddings,
  needsKey,
  needsUrl,
  parseBudget,
  parsePrice,
  purposeOf,
  retriable,
  shiftMonth,
  transcribesAudio,
  transcriptPreview,
  type UsageSummary,
  unavailable,
} from './ai';

const SUMMARY: UsageSummary = {
  enabled: true,
  month: '2026-12',
  spentUsd: 1,
  monthlyBudgetUsd: 10,
  budgetReached: false,
  features: {
    rewrite: true,
    summary: false,
    reply: true,
    copilot: false,
    classify: false,
    tone: false,
    embedding: false,
    transcription: false,
    vision: false,
  },
  dailyCap: 200,
  usedToday: 3,
};

describe('AI domain (spec 0040)', () => {
  it('knows which kinds need a key, an address and make embeddings', () => {
    expect(needsKey('ollama')).toBe(false);
    expect(needsKey('deepseek')).toBe(true);
    expect(needsUrl('openai_compatible')).toBe(true);
    expect(needsUrl('openai')).toBe(false);
    expect(makesEmbeddings('deepseek')).toBe(false);
    expect(makesEmbeddings('openai')).toBe(true);
  });

  it('parses prices and budgets as people type them', () => {
    expect(parsePrice('0,40')).toBe(0.4);
    expect(parsePrice('')).toBe(0);
    expect(parsePrice('1.1234567')).toBeNull();
    expect(parsePrice('-1')).toBeNull();
    expect(parseBudget('')).toBeNull();
    expect(parseBudget('20,5')).toBe(20.5);
    expect(parseBudget('abc')).toBeUndefined();
  });

  it('says what part of the budget is spent', () => {
    expect(budgetShare(8, 10)).toBe(0.8);
    expect(budgetShare(5, null)).toBeNull();
    expect(budgetShare(0, 0)).toBe(1);
  });

  it('says why the AI is not available and which actions an agent sees', () => {
    expect(unavailable(SUMMARY)).toBeNull();
    expect(unavailable({ ...SUMMARY, enabled: false })).toBe('disabled');
    expect(unavailable({ ...SUMMARY, budgetReached: true })).toBe('budget');
    expect(unavailable({ ...SUMMARY, usedToday: 200 })).toBe('daily');
    expect(unavailable({ ...SUMMARY, dailyCap: 0, usedToday: 999 })).toBeNull();
    expect(agentActions(SUMMARY)).toEqual({ rewrite: true, reply: true, summary: false, copilot: true });
    expect(agentActions({ ...SUMMARY, enabled: false })).toEqual({
      rewrite: false,
      reply: false,
      summary: false,
      copilot: false,
    });
    const noReply = { ...SUMMARY.features, reply: false };
    expect(agentActions({ ...SUMMARY, features: noReply }).copilot).toBe(false);
    expect(agentActions({ ...SUMMARY, features: { ...noReply, copilot: true } }).copilot).toBe(true);
    expect(agentActions(undefined).rewrite).toBe(false);
  });

  it('moves between months', () => {
    expect(shiftMonth('2026-12', 1)).toBe('2027-01');
    expect(shiftMonth('2027-01', -1)).toBe('2026-12');
  });

  it('transcribes audio only with an audio model of a provider that can (spec 0054)', () => {
    expect(purposeOf('transcription')).toBe('audio');
    expect(transcribesAudio('groq')).toBe(true);
    expect(transcribesAudio('anthropic')).toBe(false);
  });

  it('shows the start of a long transcript, cut at a word', () => {
    expect(transcriptPreview('hola')).toEqual({ text: 'hola', cut: false });
    const long = 'palabra '.repeat(60);
    const p = transcriptPreview(long);
    expect(p.cut).toBe(true);
    expect(p.text.endsWith('palabra…')).toBe(true);
    expect([...p.text].length).toBeLessThanOrEqual(281);
  });

  it('offers to try again a failed reading, not silence', () => {
    const r = { attachmentId: 'a', kind: 'transcript' as const, text: '', language: '', seconds: 0 };
    expect(retriable({ ...r, status: 'failed', reason: 'timeout' })).toBe(true);
    expect(retriable({ ...r, status: 'skipped', reason: 'no_speech' })).toBe(false);
    expect(retriable({ ...r, status: 'done', reason: null })).toBe(false);
  });
});
