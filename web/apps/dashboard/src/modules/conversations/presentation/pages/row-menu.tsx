import { Button } from '@omni/ui/components/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@omni/ui/components/dropdown-menu';
import { useNavigate } from '@tanstack/react-router';
import { CheckCircle2Icon, EllipsisVerticalIcon, RotateCcwIcon, UserCheckIcon, UserIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { useCurrentUser } from '@/modules/identity';

import type { Conversation, InboxSearch } from '../../domain/conversation';
import { useAssign, useClaim, useSetResolved } from '../hooks/mutations';

/**
 * The actions of one row of the list (spec 0039 §9): its button, or a right click on the row,
 * opens them. The same actions as the conversation's header, so nothing new to allow or deny.
 */
export function RowMenu({
  c,
  search,
  open,
  onOpenChange,
}: {
  c: Conversation;
  search: InboxSearch;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <DropdownMenu open={open} onOpenChange={onOpenChange}>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label={t('conversations.row.menu', { number: c.number })}
          className="size-7 opacity-0 transition-opacity group-hover:opacity-100 focus-visible:opacity-100 data-[state=open]:opacity-100"
        >
          <EllipsisVerticalIcon aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      {/* The actions mount only while the menu is open: no mutation per row of the list. */}
      {open ? <RowActions c={c} search={search} /> : null}
    </DropdownMenu>
  );
}

function RowActions({ c, search }: { c: Conversation; search: InboxSearch }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const me = useCurrentUser().data?.id ?? null;
  const claim = useClaim(c.id);
  const assign = useAssign(c.id);
  const resolve = useSetResolved(c.id);
  const resolved = c.status === 'resolved';
  return (
    <DropdownMenuContent align="end">
      <DropdownMenuItem
        onSelect={() => void navigate({ to: '/c/$conversationId', params: { conversationId: c.id }, search })}
      >
        {t('conversations.row.open')}
      </DropdownMenuItem>
      <DropdownMenuSeparator />
      {c.assigneeId === null && !resolved ? (
        <DropdownMenuItem onSelect={() => claim.mutate()}>
          <UserCheckIcon aria-hidden="true" />
          {t('conversations.actions.claim')}
        </DropdownMenuItem>
      ) : null}
      {me && c.assigneeId !== me && c.assigneeId !== null ? (
        <DropdownMenuItem onSelect={() => assign.mutate({ userId: me, version: c.version })}>
          <UserIcon aria-hidden="true" />
          {t('conversations.actions.assignToMe')}
        </DropdownMenuItem>
      ) : null}
      <DropdownMenuItem onSelect={() => resolve.mutate({ resolved: !resolved, version: c.version })}>
        {resolved ? <RotateCcwIcon aria-hidden="true" /> : <CheckCircle2Icon aria-hidden="true" />}
        {t(resolved ? 'conversations.actions.reopen' : 'conversations.actions.resolve')}
      </DropdownMenuItem>
    </DropdownMenuContent>
  );
}
