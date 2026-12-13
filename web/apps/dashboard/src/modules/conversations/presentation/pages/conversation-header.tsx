import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@omni/ui/components/dropdown-menu';
import { FormError } from '@omni/ui/components/form-alert';
import { ArrowLeftIcon, CheckIcon, ChevronDownIcon, RotateCcwIcon, UserCheckIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { useCurrentUser } from '@/modules/identity';
import { useCompanyMembers } from '@/modules/tenancy';

import type { Conversation } from '../../domain/conversation';
import { useAssign, useClaim, useSetResolved } from '../hooks/mutations';
import { errorMessage } from '../view-models/messages';
import { ContactName } from './conversation-list';

/** Who owns it and what the agent can do with it; every failure shows its message right here. */
export function ConversationHeader({ c, onBack }: { c: Conversation; onBack: () => void }) {
  const { t } = useTranslation();
  const me = useCurrentUser().data?.id ?? null;
  const members = useCompanyMembers().data ?? [];
  const claim = useClaim(c.id);
  const assign = useAssign(c.id);
  const resolve = useSetResolved(c.id);
  const error = claim.error ?? assign.error ?? resolve.error;
  const owner =
    c.assigneeId === null
      ? null
      : c.assigneeId === me
        ? t('conversations.actions.me')
        : (members.find((m) => m.userId === c.assigneeId)?.displayName ?? '');
  const resolved = c.status === 'resolved';
  const busy = claim.isPending || assign.isPending || resolve.isPending;

  return (
    <header className="flex flex-col gap-2 border-b p-3">
      <div className="flex flex-wrap items-center gap-2">
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="md:hidden"
          aria-label={t('conversations.thread.back')}
          onClick={onBack}
        >
          <ArrowLeftIcon aria-hidden="true" />
        </Button>
        <h2 className="min-w-0 flex-1 truncate text-base font-semibold">
          <ContactName id={c.contactId} />
        </h2>
        <Badge variant={resolved ? 'outline' : 'secondary'}>{t(`conversations.status.${c.status}`)}</Badge>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-xs text-muted-foreground">
          {t('conversations.actions.owner')}: {owner ?? t('conversations.actions.nobody')}
        </span>
        <span className="flex-1" />
        {c.assigneeId === null && !resolved ? (
          <Button type="button" size="sm" disabled={busy} onClick={() => claim.mutate()}>
            <UserCheckIcon aria-hidden="true" />
            {t('conversations.actions.claim')}
          </Button>
        ) : null}
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button type="button" size="sm" variant="outline" disabled={busy}>
              {t('conversations.actions.assignTo')}
              <ChevronDownIcon aria-hidden="true" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            {me && c.assigneeId !== me ? (
              <DropdownMenuItem onSelect={() => assign.mutate({ userId: me, version: c.version })}>
                {t('conversations.actions.assignToMe')}
              </DropdownMenuItem>
            ) : null}
            {c.assigneeId !== null ? (
              <DropdownMenuItem onSelect={() => assign.mutate({ userId: null, version: c.version })}>
                {t('conversations.actions.unassign')}
              </DropdownMenuItem>
            ) : null}
            {members.filter((m) => m.userId !== me && m.userId !== c.assigneeId).length > 0 ? (
              <>
                <DropdownMenuSeparator />
                <DropdownMenuLabel>{t('conversations.actions.members')}</DropdownMenuLabel>
                {members
                  .filter((m) => m.userId !== me && m.userId !== c.assigneeId)
                  .map((m) => (
                    <DropdownMenuItem
                      key={m.userId}
                      onSelect={() => assign.mutate({ userId: m.userId, version: c.version })}
                    >
                      {m.displayName}
                    </DropdownMenuItem>
                  ))}
              </>
            ) : null}
          </DropdownMenuContent>
        </DropdownMenu>
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={busy}
          onClick={() => resolve.mutate({ resolved: !resolved, version: c.version })}
        >
          {resolved ? <RotateCcwIcon aria-hidden="true" /> : <CheckIcon aria-hidden="true" />}
          {resolved ? t('conversations.actions.reopen') : t('conversations.actions.resolve')}
        </Button>
      </div>
      {error ? <FormError message={errorMessage(t, error)} /> : null}
    </header>
  );
}
