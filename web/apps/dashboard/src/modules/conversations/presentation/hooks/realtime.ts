import { type QueryClient, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';

import { AI_KEY } from '@/modules/ai';
import { ATTRIBUTES_KEY, VIEWS_KEY } from '@/modules/attributes';
import { CALLS_QUERY_KEY as CALLS_KEY } from '@/modules/calls';
import { CATALOG_QUERY_KEY as CATALOG_KEY } from '@/modules/catalog';
import { DEALS_QUERY_KEY as DEALS_KEY } from '@/modules/deals';
import { KNOWLEDGE_KEY } from '@/modules/knowledge';
import { NOTIFICATIONS_QUERY_KEY as NOTIFICATIONS_KEY } from '@/modules/notifications';
import { REMINDERS_QUERY_KEY as REMINDERS_KEY } from '@/modules/reminders';

import { CONVERSATIONS_KEY } from './queries';
import { heardTyping, visitorTyping } from './typing';

export type RealtimeState = 'connecting' | 'open' | 'reconnecting';

interface Frame {
  v?: unknown;
  type?: unknown;
  conversation_id?: unknown;
}

/**
 * Which queries an event makes stale (spec 0015 §7). Events carry ids only; the screen refetches
 * what it is allowed to read. Unknown versions and types are ignored.
 */
export function staleKeys(raw: string): (readonly unknown[])[] {
  let f: Frame;
  try {
    f = JSON.parse(raw) as Frame;
  } catch {
    return [];
  }
  if (f.v !== 1 || typeof f.type !== 'string') return [];
  if (f.type === 'resync')
    return [
      CONVERSATIONS_KEY,
      NOTIFICATIONS_KEY,
      REMINDERS_KEY,
      ATTRIBUTES_KEY,
      VIEWS_KEY,
      DEALS_KEY,
      CATALOG_KEY,
      CALLS_KEY,
    ];
  // The company's attributes or views changed (spec 0038): the panels, the filter and the menu refetch.
  if (f.type === 'attributes.changed') return [ATTRIBUTES_KEY];
  if (f.type === 'views.changed') return [VIEWS_KEY];
  // A call rang, was answered or ended for this person (spec 0069): the call window refetches.
  if (f.type === 'calls.changed') return [CALLS_KEY];
  // The AI spending crossed a warning or the budget changed (spec 0040): who may use it refetches.
  if (f.type === 'ai.usage.changed') return [AI_KEY];
  // A source of the knowledge base changed, or its embeddings (spec 0041): its page refetches.
  if (f.type === 'knowledge.changed') return [KNOWLEDGE_KEY];
  // A deal or a pipeline of the company changed (spec 0060): the open board and sections refetch.
  if (f.type === 'deals.changed') return [DEALS_KEY];
  // The person's notices or reminders changed (specs 0030, 0052): the bell, the center and the
  // reminders refetch.
  if (f.type === 'notification.changed') return [NOTIFICATIONS_KEY, REMINDERS_KEY];
  // "Typing" changes nothing stored (spec 0028): it is heard, never refetched.
  if (f.type === 'conversation.typing') return [];
  const id = typeof f.conversation_id === 'string' ? f.conversation_id : null;
  if (!id) return [];
  const keys: (readonly unknown[])[] = [
    [...CONVERSATIONS_KEY, 'list'],
    [...CONVERSATIONS_KEY, 'counts'],
    [...CONVERSATIONS_KEY, 'detail', id],
  ];
  if (f.type === 'message.created' || f.type === 'message.updated') keys.push([...CONVERSATIONS_KEY, 'messages', id]);
  // An order of the conversation was sent, paid or cancelled (spec 0067): the orders refetch.
  if (f.type === 'conversation.updated') keys.push([...CATALOG_KEY, 'orders']);
  // A scheduled message was scheduled, changed, sent or skipped (spec 0083): the list refetches.
  if (f.type === 'conversation.updated') keys.push([...CONVERSATIONS_KEY, 'scheduled', id]);
  // A file of the conversation was read by the AI (spec 0054): its transcripts refetch.
  if (f.type === 'message.updated') keys.push([...AI_KEY, 'readings', id]);
  return keys;
}

export function backoff(attempt: number): number {
  return Math.min(30_000, 1000 * 2 ** Math.min(attempt, 5));
}

function url(): string {
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${proto}//${window.location.host}/api/v1/realtime`;
}

function connect(qc: QueryClient, set: (s: RealtimeState) => void, signal: { stop: boolean }): () => void {
  let ws: WebSocket | null = null;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let attempt = 0;
  const open = () => {
    if (signal.stop) return;
    ws = new WebSocket(url());
    ws.onopen = () => {
      // Events may have been missed while it was down: refetch what is on screen.
      if (attempt > 0) void qc.invalidateQueries({ queryKey: CONVERSATIONS_KEY });
      attempt = 0;
      set('open');
    };
    ws.onmessage = (e: MessageEvent) => {
      if (typeof e.data !== 'string') return;
      const typing = visitorTyping(e.data);
      if (typing) heardTyping(qc, typing);
      for (const queryKey of staleKeys(e.data)) void qc.invalidateQueries({ queryKey });
    };
    ws.onclose = () => {
      if (signal.stop) return;
      set('reconnecting');
      timer = setTimeout(open, backoff(attempt++));
    };
  };
  open();
  return () => {
    signal.stop = true;
    clearTimeout(timer);
    ws?.close();
  };
}

/** Keeps the inbox live while it is on screen; shows whether the connection is up. */
export function useRealtime(): RealtimeState {
  const qc = useQueryClient();
  const [state, setState] = useState<RealtimeState>('connecting');
  useEffect(() => {
    if (typeof WebSocket === 'undefined') return;
    return connect(qc, setState, { stop: false });
  }, [qc]);
  return state;
}
