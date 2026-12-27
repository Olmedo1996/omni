import { useCurrentUser } from '@/modules/identity';

import { useAssign, useSetResolved } from '../hooks/mutations';
import { useConversation } from '../hooks/queries';

export type ConversationKey = 'resolve' | 'reopen' | 'assignMe';

/**
 * Alt + E, Alt + O and Alt + A on the open conversation (spec 0057, as libredesk does): the same
 * steps as the palette's. Returns whether the key did something, so the page lets it through
 * otherwise.
 */
export function useConversationKeys(conversationId: string | null, onResolved: () => void) {
  const id = conversationId ?? '';
  const conv = useConversation(id).data;
  const me = useCurrentUser().data?.id ?? null;
  const assign = useAssign(id);
  const resolve = useSetResolved(id);
  return (key: ConversationKey): boolean => {
    if (!conv || conv.id !== conversationId) return false;
    const resolved = conv.status === 'resolved';
    if (key === 'assignMe') {
      if (!me || conv.assigneeId === me || assign.isPending) return false;
      assign.mutate({ userId: me, version: conv.version });
      return true;
    }
    if ((key === 'resolve') === resolved || resolve.isPending) return false;
    resolve.mutate(
      { resolved: key === 'resolve', version: conv.version },
      { onSuccess: (c) => (c.status === 'resolved' ? onResolved() : undefined) },
    );
    return true;
  };
}
