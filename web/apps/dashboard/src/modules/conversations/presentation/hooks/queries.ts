import { useInfiniteQuery, useQuery } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import { type ConversationFilter, mergeMessages, type TeamScope, teamScopeParam } from '../../domain/conversation';

export const CONVERSATIONS_KEY = ['conversations'] as const;

/** How often the detail of a web chat looks again whether its visitor is connected (spec 0028). */
const VISITOR_REFRESH = 60_000;

/** `advanced` is the filter of spec 0038 as JSON, as the address has it. */
export function useConversationList(filter: ConversationFilter, team: TeamScope | null, advanced?: string) {
  const c = useContainer();
  return useInfiniteQuery({
    queryKey: [...CONVERSATIONS_KEY, 'list', filter, teamScopeParam(team) ?? 'all', advanced ?? ''],
    queryFn: ({ pageParam }) => c.conversations.list(filter, team, pageParam, advanced),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.nextCursor,
  });
}

/** Numbers of the tabs. Realtime events invalidate the whole `conversations` key, so they stay fresh. */
export function useCounts() {
  const c = useContainer();
  return useQuery({
    queryKey: [...CONVERSATIONS_KEY, 'counts'],
    queryFn: () => c.conversations.counts(),
    retry: false,
  });
}

export function useConversation(id: string) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CONVERSATIONS_KEY, 'detail', id],
    queryFn: () => c.conversations.get(id),
    retry: false,
    enabled: id !== '',
    // Whether the web chat visitor is connected changes with no event: look again now and then.
    refetchInterval: (q) => (q.state.data?.visitor ? VISITOR_REFRESH : false),
  });
}

/** The thread: the newest page first, older ones on demand; merged into seq order. */
export function useThread(id: string) {
  const c = useContainer();
  const q = useInfiniteQuery({
    queryKey: [...CONVERSATIONS_KEY, 'messages', id],
    queryFn: ({ pageParam }) => c.conversations.messages(id, pageParam),
    initialPageParam: null as number | null,
    getNextPageParam: (last) => (last.hasMore ? (last.items[0]?.seq ?? null) : null),
    retry: false,
  });
  const messages = mergeMessages([], q.data?.pages.flatMap((p) => p.items) ?? []);
  return { ...q, messages };
}

/**
 * What happened to the conversation (spec 0011), shown in the thread (spec 0031, 0039). Under
 * the detail key, so the realtime events of the conversation read it again.
 */
export function useActivity(id: string) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CONVERSATIONS_KEY, 'detail', id, 'activity'],
    queryFn: () => c.conversations.activity(id),
    enabled: id !== '',
    retry: false,
    staleTime: 30_000,
  });
}

/** The other conversations of the contact, for the panel (spec 0039). Under the list key, so realtime refreshes it. */
export function useContactConversations(contactId: string) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CONVERSATIONS_KEY, 'list', 'contact', contactId],
    queryFn: () => c.conversations.byContact(contactId),
    enabled: contactId !== '',
    staleTime: 30_000,
  });
}

/** The most used tags, to suggest while tagging. Refreshed rarely: it is only a hint. */
export function useTagSuggestions() {
  const c = useContainer();
  return useQuery({
    queryKey: [...CONVERSATIONS_KEY, 'tags'],
    queryFn: () => c.conversations.tagSuggestions(),
    staleTime: 60_000,
  });
}

/**
 * The approved templates of an inbox (spec 0020), page by page. Only asked for when the picker
 * opens; the backend caches Meta's answer, so a short stale time is enough.
 */
export function useTemplates(inboxId: string, enabled: boolean) {
  const c = useContainer();
  return useInfiniteQuery({
    queryKey: [...CONVERSATIONS_KEY, 'templates', inboxId],
    queryFn: ({ pageParam }) => c.conversations.templates(inboxId, pageParam),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.nextCursor,
    enabled,
    retry: false,
    staleTime: 60_000,
  });
}

/** What the storage allows (spec 0029): it changes only with the server's configuration. */
export function useFileSettings() {
  const c = useContainer();
  return useQuery({
    queryKey: [...CONVERSATIONS_KEY, 'file-settings'],
    queryFn: () => c.conversations.fileSettings(),
    staleTime: 30 * 60_000,
    retry: false,
  });
}

/** The sanitized HTML of a mail (spec 0035), read only when the agent opens the original. */
export function useMessageEmail(conversationId: string, messageId: string, enabled: boolean) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CONVERSATIONS_KEY, 'detail', conversationId, 'email', messageId],
    queryFn: () => c.conversations.messageEmail(conversationId, messageId),
    enabled: enabled && conversationId !== '' && messageId !== '',
    retry: false,
    staleTime: Number.POSITIVE_INFINITY, // a stored mail never changes
  });
}

/** The earlier texts of a message (spec 0055), read when the person opens them. */
export function useMessageVersions(conversationId: string, messageId: string, enabled: boolean) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CONVERSATIONS_KEY, 'versions', conversationId, messageId],
    queryFn: () => c.conversations.messageVersions(conversationId, messageId),
    enabled,
    retry: false,
  });
}

/** The channels of a contact's conversations with their counts (spec 0065). */
export function useContactChannels(contactId: string) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CONVERSATIONS_KEY, 'list', 'contact', contactId, 'channels'],
    queryFn: () => c.conversations.contactChannels(contactId),
    enabled: contactId !== '',
    staleTime: 30_000,
  });
}

/** The newest conversations of a contact on one channel, or on all of them (spec 0065). */
export function useContactConversationsOn(contactId: string, channel: string | null) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CONVERSATIONS_KEY, 'list', 'contact', contactId, 'on', channel ?? ''],
    queryFn: () => c.conversations.byContact(contactId, channel ?? undefined),
    enabled: contactId !== '',
    staleTime: 30_000,
  });
}
