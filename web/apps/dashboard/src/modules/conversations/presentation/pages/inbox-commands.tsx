import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useCurrentUser } from '@/modules/identity';
import { type Macro, MacroPreviewDialog, useMacros } from '@/modules/replies';
import { ownTeams, useTeams } from '@/modules/teams';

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
  onTeam,
  onMove,
  onHelp,
  onInsertReply,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  conversationId: string | null;
  onFilter: (f: ConversationFilter) => void;
  /** Opens a team view: `mine` or a team id (spec 0019). */
  onTeam: (team: string) => void;
  onMove: (direction: 1 | -1) => void;
  onHelp: () => void;
  /** Opens the `/` menu of canned replies in the composer (spec 0024 §9). */
  onInsertReply: () => void;
}) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const id = conversationId ?? '';
  const conv = useConversation(id).data;
  const me = useCurrentUser().data?.id ?? null;
  const claim = useClaim(id);
  const assign = useAssign(id);
  const resolve = useSetResolved(id);
  const mine = ownTeams(useTeams().data ?? []);
  const macros = useMacros().data ?? [];
  const [macro, setMacro] = useState<Macro | null>(null);
  const [previewing, setPreviewing] = useState(false);
  // "Go to team…": the same views as the Teams section of the menu.
  const teamViews =
    mine.length === 0
      ? []
      : [{ team: 'mine', name: t('conversations.teams.mine') }, ...mine.map((m) => ({ team: m.id, name: m.name }))];

  const commands: Command[] = [
    ...FILTERS.map((f) => ({
      id: `filter-${f}`,
      label: t('conversations.palette.goFilter', { name: t(`conversations.filters.${f}`) }),
      run: () => onFilter(f),
    })),
    ...teamViews.map((v) => ({
      id: `team-${v.team}`,
      label: t('conversations.palette.goTeam', { name: v.name }),
      run: () => onTeam(v.team),
    })),
    { id: 'next', label: t('conversations.palette.next'), hint: 'j', run: () => onMove(1) },
    { id: 'previous', label: t('conversations.palette.previous'), hint: 'k', run: () => onMove(-1) },
    { id: 'contacts', label: t('conversations.palette.goContacts'), run: () => void navigate({ to: '/contacts' }) },
    { id: 'help', label: t('conversations.palette.help'), hint: '?', run: onHelp },
  ];
  if (conv) {
    // "Apply macro: …" and "Insert reply…" (spec 0024 §9), after the conversation's own actions.
    commands.unshift(
      ...macros.map((m) => ({
        id: `macro-${m.id}`,
        label: t('replies.palette.applyMacro', { name: m.name }),
        run: () => {
          setMacro(m);
          setPreviewing(true);
        },
      })),
    );
    if (conv.status !== 'resolved') {
      commands.unshift({ id: 'insert-reply', label: t('replies.palette.insertReply'), run: onInsertReply });
    }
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
  return (
    <>
      <CommandPalette open={open} onOpenChange={onOpenChange} commands={commands} />
      {conv ? (
        <MacroPreviewDialog
          conversationId={conv.id}
          macro={macro}
          open={previewing}
          onOpenChange={setPreviewing}
          onApplied={() => undefined}
        />
      ) : null}
    </>
  );
}
