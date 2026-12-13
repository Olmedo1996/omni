import { useNavigate } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';

import { useCurrentUser } from '@/modules/identity';

import type { ConversationFilter } from '../../domain/conversation';
import { type Command, CommandPalette } from '../components/command-palette';
import { useAssign, useClaim, useSetResolved } from '../hooks/mutations';
import { useConversation } from '../hooks/queries';
import { FILTERS } from './conversation-list';

/** The palette of the inbox: filters and navigation always; the actions of the open conversation. */
export function InboxCommands({
  open,
  onOpenChange,
  conversationId,
  onFilter,
  onMove,
  onHelp,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  conversationId: string | null;
  onFilter: (f: ConversationFilter) => void;
  onMove: (direction: 1 | -1) => void;
  onHelp: () => void;
}) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const id = conversationId ?? '';
  const conv = useConversation(id).data;
  const me = useCurrentUser().data?.id ?? null;
  const claim = useClaim(id);
  const assign = useAssign(id);
  const resolve = useSetResolved(id);

  const commands: Command[] = [
    ...FILTERS.map((f) => ({
      id: `filter-${f}`,
      label: t('conversations.palette.goFilter', { name: t(`conversations.filters.${f}`) }),
      run: () => onFilter(f),
    })),
    { id: 'next', label: t('conversations.palette.next'), hint: 'j', run: () => onMove(1) },
    { id: 'previous', label: t('conversations.palette.previous'), hint: 'k', run: () => onMove(-1) },
    { id: 'contacts', label: t('conversations.palette.goContacts'), run: () => void navigate({ to: '/contacts' }) },
    { id: 'help', label: t('conversations.palette.help'), hint: '?', run: onHelp },
  ];
  if (conv) {
    const resolved = conv.status === 'resolved';
    if (conv.assigneeId === null && !resolved) {
      commands.unshift({ id: 'claim', label: t('conversations.actions.claim'), run: () => claim.mutate() });
    }
    if (me && conv.assigneeId !== me) {
      commands.unshift({
        id: 'assign-me',
        label: t('conversations.actions.assignToMe'),
        run: () => assign.mutate({ userId: me, version: conv.version }),
      });
    }
    commands.unshift({
      id: 'resolve',
      label: resolved ? t('conversations.actions.reopen') : t('conversations.actions.resolve'),
      run: () => resolve.mutate({ resolved: !resolved, version: conv.version }),
    });
  }
  return <CommandPalette open={open} onOpenChange={onOpenChange} commands={commands} />;
}
