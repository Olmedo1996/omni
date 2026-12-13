import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@omni/ui/components/empty';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Link } from '@tanstack/react-router';
import { InboxIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { contactDisplayName, useContact } from '@/modules/contacts';
import type { Conversation, ConversationFilter } from '../../domain/conversation';
import { VirtualList } from '../components/virtual-list';
import { useConversationList, useCounts } from '../hooks/queries';
import { cx as cn } from '../view-models/classes';
import { useDateText } from '../view-models/dates';

export const FILTERS: ConversationFilter[] = ['mine', 'unassigned', 'open', 'resolved'];

export function FilterBar({
  value,
  onChange,
}: {
  value: ConversationFilter;
  onChange: (f: ConversationFilter) => void;
}) {
  const { t } = useTranslation();
  const counts = useCounts().data;
  return (
    <fieldset aria-label={t('conversations.filters.label')} className="m-0 min-w-0 flex flex-wrap gap-1 border-b p-2">
      {FILTERS.map((f) => (
        <Button
          key={f}
          type="button"
          size="sm"
          variant={f === value ? 'secondary' : 'ghost'}
          aria-pressed={f === value}
          onClick={() => onChange(f)}
        >
          {t(`conversations.filters.${f}`)}
          {counts ? <span className="ml-1 text-xs tabular-nums text-muted-foreground">{counts[f]}</span> : null}
        </Button>
      ))}
    </fieldset>
  );
}

/** Name of the contact; the query is shared with the thread header, so it is fetched once. */
export function ContactName({ id }: { id: string }) {
  const { t } = useTranslation();
  const q = useContact(id);
  if (q.isPending) return <Skeleton className="h-4 w-28" />;
  const name = q.data ? contactDisplayName(q.data) : '';
  return <>{name || t('conversations.row.unknownContact')}</>;
}

function Row({ c, active }: { c: Conversation; active: boolean }) {
  const { t } = useTranslation();
  const date = useDateText();
  return (
    <Link
      to="/c/$conversationId"
      params={{ conversationId: c.id }}
      aria-current={active ? 'true' : undefined}
      aria-label={t('conversations.row.number', { number: c.number })}
      className={cn('flex flex-col gap-1 border-b px-4 py-3 text-sm hover:bg-muted/60', active && 'bg-muted')}
    >
      <span className="flex items-center gap-2">
        {c.unread ? (
          <span
            role="img"
            aria-label={t('conversations.row.unread')}
            className="size-2 shrink-0 rounded-full bg-primary"
          />
        ) : null}
        <span className={cn('min-w-0 flex-1 truncate', c.unread ? 'font-semibold' : 'font-medium')}>
          <ContactName id={c.contactId} />
        </span>
        <span className="shrink-0 text-xs text-muted-foreground">#{c.number}</span>
      </span>
      <span className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
        <Badge variant={c.status === 'resolved' ? 'outline' : 'secondary'}>
          {t(`conversations.status.${c.status}`)}
        </Badge>
        <time dateTime={c.lastActivityAt.toISOString()}>{date(c.lastActivityAt)}</time>
      </span>
    </Link>
  );
}

export function ConversationList({ filter, activeId }: { filter: ConversationFilter; activeId: string | null }) {
  const { t } = useTranslation();
  const q = useConversationList(filter);
  if (q.isPending) {
    return (
      <div className="flex flex-col gap-2 p-3" aria-busy="true">
        {[0, 1, 2, 3].map((i) => (
          <Skeleton key={i} className="h-14 w-full" />
        ))}
      </div>
    );
  }
  if (q.isError) {
    return (
      <div role="alert" className="flex flex-col items-start gap-2 p-4 text-sm">
        {t('conversations.inbox.loadingError')}
        <Button type="button" size="sm" variant="outline" onClick={() => void q.refetch()}>
          {t('common.retry')}
        </Button>
      </div>
    );
  }
  const items = q.data.pages.flatMap((p) => p.items);
  if (items.length === 0) {
    return (
      <Empty>
        <EmptyHeader>
          <EmptyMedia variant="icon">
            <InboxIcon aria-hidden="true" />
          </EmptyMedia>
          <EmptyTitle>
            {t(filter === 'open' ? 'conversations.inbox.empty' : 'conversations.inbox.emptyFilter')}
          </EmptyTitle>
          <EmptyDescription>{t('conversations.inbox.emptyDescription')}</EmptyDescription>
        </EmptyHeader>
      </Empty>
    );
  }
  return (
    <VirtualList
      items={items}
      itemKey={(c) => c.id}
      estimate={68}
      label={t('conversations.inbox.title')}
      render={(c) => <Row c={c} active={c.id === activeId} />}
      footer={
        q.hasNextPage ? (
          <div className="p-3">
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="w-full"
              disabled={q.isFetchingNextPage}
              onClick={() => void q.fetchNextPage()}
            >
              {t('conversations.inbox.loadMore')}
            </Button>
          </div>
        ) : null
      }
    />
  );
}
