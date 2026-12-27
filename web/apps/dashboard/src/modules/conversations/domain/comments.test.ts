import { describe, expect, it } from 'vitest';
import { isAnswerableComment, privateReplyState, replyProblem } from './comments';
import type { Message, MessageComment } from './conversation';

const comment = (over: Partial<MessageComment> = {}): MessageComment => ({
  postRef: '1_2',
  postUrl: null,
  parentRef: null,
  hidden: false,
  privateReplyId: null,
  privateReplyUntil: new Date('2026-12-30T10:00:00Z'),
  ...over,
});

describe('comments', () => {
  it('knows whether the private reply can still go', () => {
    const now = new Date('2026-12-27T10:00:00Z');
    expect(privateReplyState({ comment: comment() }, now)).toBe('available');
    expect(privateReplyState({ comment: comment({ privateReplyId: 'm1' }) }, now)).toBe('used');
    expect(privateReplyState({ comment: comment() }, new Date('2026-12-31T10:00:00Z'))).toBe('expired');
    expect(privateReplyState({ comment: null }, now)).toBeNull();
  });

  it('checks the text of an answer against the limits of each kind', () => {
    expect(replyProblem('  ', 'public')).toBe('empty');
    expect(replyProblem('a'.repeat(2000), 'public')).toBeNull();
    expect(replyProblem('a'.repeat(1001), 'private')).toBe('too_long');
    expect(replyProblem('😀'.repeat(1000), 'private')).toBeNull();
  });

  it('answers only a comment of the contact that is still there', () => {
    const m = { comment: comment(), direction: 'incoming', deletedAt: null, contentType: 'comment' } as Message;
    expect(isAnswerableComment(m)).toBe(true);
    expect(isAnswerableComment({ ...m, deletedAt: new Date() })).toBe(false);
    expect(isAnswerableComment({ ...m, comment: null })).toBe(false);
  });
});
