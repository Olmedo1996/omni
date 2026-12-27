import type { Message } from './conversation';

/** Limits of an answer to a comment (spec 0061 §5): Meta's for comments and for direct messages. */
export const MAX_PUBLIC_REPLY = 2000;
export const MAX_PRIVATE_REPLY = 1000;

/** Whether the one private reply of a comment can still go now. */
export type PrivateReplyState = 'available' | 'used' | 'expired';

export function privateReplyState(m: Pick<Message, 'comment'>, now: Date): PrivateReplyState | null {
  const c = m.comment;
  if (!c) return null;
  if (c.privateReplyId) return 'used';
  return now < c.privateReplyUntil ? 'available' : 'expired';
}

/** Whether a comment can be answered at all: it is still there, as the contact wrote it. */
export function isAnswerableComment(m: Message): boolean {
  return Boolean(m.comment) && m.direction === 'incoming' && !m.deletedAt && m.contentType === 'comment';
}

/** Why an answer cannot go as written: empty, or longer than the network takes. */
export function replyProblem(body: string, kind: 'public' | 'private'): 'empty' | 'too_long' | null {
  if (body.trim() === '') return 'empty';
  const max = kind === 'public' ? MAX_PUBLIC_REPLY : MAX_PRIVATE_REPLY;
  return [...body].length > max ? 'too_long' : null;
}
