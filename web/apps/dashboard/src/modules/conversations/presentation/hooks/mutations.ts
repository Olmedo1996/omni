import { type InfiniteData, useMutation, useQueryClient } from '@tanstack/react-query';
import { useCallback } from 'react';

import { useContainer } from '@/shared/di/container-context';

import type { BulkRequest } from '../../domain/bulk';
import type {
  CommentReply,
  Conversation,
  Message,
  MessageEdit,
  MessagePage,
  MessageRedaction,
  OutgoingMessage,
  Priority,
  ResolveValue,
} from '../../domain/conversation';
import { RequiredAttributesMissingError } from '../../domain/errors';
import { CONVERSATIONS_KEY } from './queries';
import { askToResolve } from './resolve-prompt';

/** What changes after an action: the detail is replaced, the lists and the thread refetch. */
function useRefresh() {
  const qc = useQueryClient();
  return (conversation?: Conversation, id?: string) => {
    // Only GET /conversations/{id} carries the window and the channel: keep them until it refetches.
    if (conversation) {
      qc.setQueryData<Conversation>([...CONVERSATIONS_KEY, 'detail', conversation.id], (old) => ({
        ...conversation,
        replyWindow: conversation.replyWindow ?? old?.replyWindow,
        channel: conversation.channel ?? old?.channel,
      }));
    }
    void qc.invalidateQueries({ queryKey: [...CONVERSATIONS_KEY, 'list'] });
    void qc.invalidateQueries({ queryKey: [...CONVERSATIONS_KEY, 'counts'] });
    const target = conversation?.id ?? id;
    if (target) {
      void qc.invalidateQueries({ queryKey: [...CONVERSATIONS_KEY, 'detail', target] });
      void qc.invalidateQueries({ queryKey: [...CONVERSATIONS_KEY, 'messages', target] });
    }
  };
}

export function useSendMessage(id: string) {
  const c = useContainer();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: (m: OutgoingMessage) => c.conversations.send(id, m),
    onSettled: () => refresh(undefined, id),
  });
}

export function useClaim(id: string) {
  const c = useContainer();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: () => c.conversations.claim(id),
    onSuccess: (conv) => refresh(conv),
    onError: () => refresh(undefined, id),
  });
}

/** «Detener» on a conversation the AI assistant attends (spec 0048). */
export function useStopAssistant(id: string) {
  const c = useContainer();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: () => c.conversations.stopAssistant(id),
    onSuccess: (conv) => refresh(conv),
    onError: () => refresh(undefined, id),
  });
}

/** «Detener» on a conversation a flow attends (spec 0063). */
export function useStopFlow(id: string) {
  const c = useContainer();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: () => c.conversations.stopFlow(id),
    onSuccess: (conv) => refresh(conv),
    onError: () => refresh(undefined, id),
  });
}

export function useAssign(id: string) {
  const c = useContainer();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: (v: { userId: string | null; version: number }) => c.conversations.assign(id, v.userId, v.version),
    onSuccess: (conv) => refresh(conv),
    onError: () => refresh(undefined, id),
  });
}

export function useSetResolved(id: string) {
  const c = useContainer();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: (v: { resolved: boolean; version: number; attributes?: Record<string, ResolveValue> }) =>
      v.resolved ? c.conversations.resolve(id, v.version, v.attributes) : c.conversations.reopen(id, v.version),
    onSuccess: (conv) => refresh(conv),
    onError: (err, v) => {
      // Spec 0053: an empty required attribute asks for it where the inbox shows the prompt.
      if (err instanceof RequiredAttributesMissingError && v.attributes === undefined) askToResolve(id, err.keys);
      refresh(undefined, id);
    },
  });
}

/** Snoozes the conversation until a time, or with null until the customer writes (spec 0052). */
export function useSnooze(id: string) {
  const c = useContainer();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: (until: Date | null) => c.conversations.snooze(id, until),
    onSuccess: (conv) => refresh(conv),
    onError: () => refresh(undefined, id),
  });
}

export function useMarkRead(id: string) {
  const c = useContainer();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: (seq: number) => c.conversations.markRead(id, seq),
    onSuccess: () => void refresh(undefined, id),
  });
}

export function useSetPriority(id: string) {
  const c = useContainer();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: (v: { priority: Priority; version: number }) => c.conversations.setPriority(id, v.priority, v.version),
    onSuccess: (conv) => refresh(conv),
    onError: () => refresh(undefined, id),
  });
}

/** Hands the conversation to a team (null: no team). The server may release the owner too. */
export function useSetTeam(id: string) {
  const c = useContainer();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: (v: { teamId: string | null; version: number }) => c.conversations.setTeam(id, v.teamId, v.version),
    onSuccess: (conv) => refresh(conv),
    onError: () => refresh(undefined, id),
  });
}

export function useSetTags(id: string) {
  const c = useContainer();
  const qc = useQueryClient();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: (tags: string[]) => c.conversations.setTags(id, tags),
    onSuccess: (conv) => {
      refresh(conv);
      void qc.invalidateQueries({ queryKey: [...CONVERSATIONS_KEY, 'tags'] });
    },
    onError: () => refresh(undefined, id),
  });
}

/** One action on the selected conversations (spec 0026). Everything they show refetches after. */
export function useBulk() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (r: BulkRequest) => c.conversations.bulk(r),
    onSettled: () => void qc.invalidateQueries({ queryKey: CONVERSATIONS_KEY }),
  });
}

/** Uploads one file to send later in this conversation (spec 0029); each draft file calls it once. */
export function useUploadFile(conversationId: string) {
  const c = useContainer();
  return useCallback((file: File) => c.conversations.upload(conversationId, file), [c, conversationId]);
}

/** Puts, changes or removes (emoji "") the person's reaction to a message (spec 0045). */
export function useSetReaction(id: string) {
  const c = useContainer();
  const qc = useQueryClient();
  const key = [...CONVERSATIONS_KEY, 'messages', id];
  return useMutation({
    mutationFn: ({ messageId, emoji }: { messageId: string; emoji: string }) =>
      c.conversations.setReaction(id, messageId, emoji),
    onSuccess: (reactions, { messageId }) => {
      // The answer is the message's reactions: show them at once, the event refetches anyway.
      qc.setQueryData<InfiniteData<MessagePage>>(key, (old) =>
        old
          ? {
              ...old,
              pages: old.pages.map((p) => ({
                ...p,
                items: p.items.map((m) => (m.id === messageId ? { ...m, reactions } : m)),
              })),
            }
          : old,
      );
    },
    onError: () => void qc.invalidateQueries({ queryKey: key }),
  });
}

/** Puts the message the backend answered in the thread at once; the event refetches anyway. */
function useReplaceMessage(id: string) {
  const qc = useQueryClient();
  const key = [...CONVERSATIONS_KEY, 'messages', id];
  return (m: Message) =>
    qc.setQueryData<InfiniteData<MessagePage>>(key, (old) =>
      old
        ? {
            ...old,
            pages: old.pages.map((p) => ({
              ...p,
              items: p.items.map((x) => (x.id === m.id ? { ...x, ...m, reactions: x.reactions } : x)),
            })),
          }
        : old,
    );
}

/** A new text for a message or note (spec 0055). */
export function useEditMessage(id: string) {
  const c = useContainer();
  const qc = useQueryClient();
  const replace = useReplaceMessage(id);
  return useMutation({
    mutationFn: ({ messageId, edit }: { messageId: string; edit: MessageEdit }) =>
      c.conversations.editMessage(id, messageId, edit),
    onSuccess: (m) => {
      replace(m);
      void qc.invalidateQueries({ queryKey: [...CONVERSATIONS_KEY, 'versions', id, m.id] });
      void qc.invalidateQueries({ queryKey: [...CONVERSATIONS_KEY, 'list'] });
    },
    onError: () => void qc.invalidateQueries({ queryKey: [...CONVERSATIONS_KEY, 'messages', id] }),
  });
}

/** Hides data in a stored message by hand (spec 0066 §4.5). */
export function useRedactMessage(id: string) {
  const c = useContainer();
  const qc = useQueryClient();
  const replace = useReplaceMessage(id);
  return useMutation({
    mutationFn: ({ messageId, redaction }: { messageId: string; redaction: MessageRedaction }) =>
      c.conversations.redactMessage(id, messageId, redaction),
    onSuccess: (m) => {
      replace(m);
      void qc.invalidateQueries({ queryKey: [...CONVERSATIONS_KEY, 'versions', id, m.id] });
      void qc.invalidateQueries({ queryKey: [...CONVERSATIONS_KEY, 'list'] });
    },
    onError: () => void qc.invalidateQueries({ queryKey: [...CONVERSATIONS_KEY, 'messages', id] }),
  });
}

/** Takes a message or note back (spec 0055). */
export function useDeleteMessage(id: string) {
  const c = useContainer();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: (messageId: string) => c.conversations.deleteMessage(id, messageId),
    onSettled: () => refresh(undefined, id),
  });
}

/** Answers a comment in public or by its one private message (spec 0061). */
export function useReplyComment(id: string) {
  const c = useContainer();
  const refresh = useRefresh();
  return useMutation({
    mutationFn: ({
      messageId,
      kind,
      body,
      clientId,
    }: {
      messageId: string;
      kind: CommentReply;
      body: string;
      clientId: string;
    }) => c.conversations.replyComment(id, messageId, kind, body, clientId),
    onSettled: () => refresh(undefined, id),
  });
}

/** Hides a comment on its post, or shows it again (spec 0061). */
export function useSetCommentHidden(id: string) {
  const c = useContainer();
  const replace = useReplaceMessage(id);
  return useMutation({
    mutationFn: ({ messageId, hidden }: { messageId: string; hidden: boolean }) =>
      c.conversations.setCommentHidden(id, messageId, hidden),
    onSuccess: (m) => replace(m),
  });
}
