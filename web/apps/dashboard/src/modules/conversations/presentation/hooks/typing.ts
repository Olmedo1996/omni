import { type QueryClient, useQuery, useQueryClient } from '@tanstack/react-query';
import { useCallback, useEffect, useRef, useState } from 'react';

import { useContainer } from '@/shared/di/container-context';

// "Typing" in web chats (spec 0028). Nothing is stored: the visitor's typing lives in the query
// cache until it fades, and the person's own is sent while they write.

/** The widget repeats "typing" every 3 s while the visitor writes: after this long without one it fades. */
export const VISITOR_TYPING_FOR = 8000;
/** Most often the person's "typing" is sent while they write. */
export const AGENT_TYPING_EVERY = 3000;
/** The person stops "typing" after this long without a key. */
export const AGENT_TYPING_IDLE = 4000;

const typingKey = (id: string) => ['visitor-typing', id] as const;

interface TypingFrame {
  conversationId: string;
  typing: boolean;
}

/** The "visitor is typing" news of a realtime frame, or null for any other frame. */
export function visitorTyping(raw: string): TypingFrame | null {
  let f: { v?: unknown; type?: unknown; actor?: unknown; typing?: unknown; conversation_id?: unknown };
  try {
    f = JSON.parse(raw) as typeof f;
  } catch {
    return null;
  }
  if (f.v !== 1 || f.type !== 'conversation.typing' || f.actor !== 'visitor') return null;
  if (typeof f.conversation_id !== 'string') return null;
  return { conversationId: f.conversation_id, typing: f.typing === true };
}

/** Records what the visitor of a conversation is doing: until when "typing" shows (0: not). */
export function heardTyping(qc: QueryClient, f: TypingFrame, now = Date.now()): void {
  qc.setQueryData(typingKey(f.conversationId), f.typing ? now + VISITOR_TYPING_FOR : 0);
}

/**
 * Whether the web chat visitor of the conversation is writing now. The open conversation
 * forgets it when it closes (`forget`); a row of the list only reads it (spec 0039).
 */
export function useVisitorTyping(id: string, forget = true): boolean {
  const qc = useQueryClient();
  const until =
    useQuery({ queryKey: typingKey(id), queryFn: () => 0, enabled: false, initialData: 0, staleTime: Infinity }).data ??
    0;
  const [, fade] = useState(0);
  useEffect(() => {
    const left = until - Date.now();
    if (left <= 0) return;
    const timer = setTimeout(() => fade((n) => n + 1), left);
    return () => clearTimeout(timer);
  }, [until]);
  // A conversation left behind forgets its visitor's typing.
  useEffect(() => {
    if (!forget) return;
    return () => qc.removeQueries({ queryKey: typingKey(id), exact: true });
  }, [qc, id, forget]);
  return until > Date.now();
}

/**
 * Sends the person's "typing" to the web chat visitor while they write: at most every few
 * seconds, then "stopped" when they pause, send or leave the conversation. Failures are ignored:
 * it is a hint, never a reason to stop writing.
 */
export function useAgentTyping(id: string, enabled: boolean): { typing: () => void; stop: () => void } {
  const c = useContainer();
  const sentAt = useRef(0);
  const idle = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const stop = useCallback(() => {
    clearTimeout(idle.current);
    if (sentAt.current === 0) return;
    sentAt.current = 0;
    c.conversations.setTyping(id, false).catch(() => undefined);
  }, [c, id]);
  const typing = useCallback(() => {
    if (!enabled) return;
    const now = Date.now();
    if (now - sentAt.current > AGENT_TYPING_EVERY) {
      sentAt.current = now;
      c.conversations.setTyping(id, true).catch(() => undefined);
    }
    clearTimeout(idle.current);
    idle.current = setTimeout(stop, AGENT_TYPING_IDLE);
  }, [c, id, enabled, stop]);
  useEffect(() => stop, [stop]);
  return { typing, stop };
}
