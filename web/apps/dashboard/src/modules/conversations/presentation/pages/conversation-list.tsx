import { Avatar, AvatarFallback } from '@omni/ui/components/avatar';
import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { Checkbox } from '@omni/ui/components/checkbox';
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@omni/ui/components/empty';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Link } from '@tanstack/react-router';
import { CornerUpLeftIcon, HourglassIcon, InboxIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { contactDisplayName, useContact } from '@/modules/contacts';
import { useInbox } from '@/modules/inboxes';
import { useTeams } from '@/modules/teams';

import {
  type Conversation,
  type ConversationFilter,
  type InboxSearch,
  slaDeadline,
  slaUrgency,
  type TeamScope,
} from '../../domain/conversation';
import { ChannelIcon } from '../components/channel-icon';
import { PriorityMark } from '../components/priority-mark';
import { SlaChip } from '../components/sla-chip';
import { VirtualList } from '../components/virtual-list';
import { useConversationList, useCounts } from '../hooks/queries';
import { useVisitorTyping } from '../hooks/typing';
import { ageText } from '../view-models/age';
import { cx as cn } from '../view-models/classes';
import { useMinuteClock } from '../view-models/sla';
import { RowMenu } from './row-menu';

export const FILTERS: ConversationFilter[] = ['mine', 'unassigned', 'open', 'resolved', 'at_risk', 'assistant'];

export function FilterBar({
  value,
  onChange,
  scoped = false,
}: {
  value: ConversationFilter;
  onChange: (f: ConversationFilter) => void;
  /** In a team view the numbers would count every team (spec 0019 leaves per-team counts out). */
  scoped?: boolean;
}) {
  const { t } = useTranslation();
  const all = useCounts().data;
  const counts = scoped ? undefined : all;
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
          {counts && f !== 'at_risk' && f !== 'assistant' ? (
            <span className="ml-1 text-xs tabular-nums text-muted-foreground">{counts[f]}</span>
          ) : null}
        </Button>
      ))}
    </fieldset>
  );
}

/** Name of a team, from the one list of teams; nothing while it loads or once it was deleted. */
function TeamLabel({ id }: { id: string }) {
  const { t } = useTranslation();
  const name = useTeams().data?.find((team) => team.id === id)?.name;
  if (!name) return null;
  return (
    <Badge variant="outline" aria-label={t('conversations.row.team', { name })}>
      {name}
    </Badge>
  );
}

/** Name of the contact; the query is shared with the thread header, so it is fetched once. */
/** The channel of the row's inbox (spec 0030 §9.2): the inbox list is already cached. */
function RowChannel({ inboxId }: { inboxId: string }) {
  const inbox = useInbox(inboxId).data;
  if (!inbox) return null;
  return <ChannelIcon provider={inbox.connection.provider} label={inbox.name} />;
}

export function ContactName({ id }: { id: string }) {
  const { t } = useTranslation();
  const q = useContact(id);
  if (q.isPending) return <Skeleton className="h-4 w-28" />;
  const name = q.data ? contactDisplayName(q.data) : '';
  return <>{name || t('conversations.row.unknownContact')}</>;
}

/** Initials of a name for the avatar; "?" when the contact has none. */
function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  const letters = [parts[0], parts.length > 1 ? parts[parts.length - 1] : undefined]
    .map((p) => (p ? Array.from(p)[0] : ''))
    .join('');
  return letters.toUpperCase() || '?';
}

// Avatar colours (spec 0039 §14.5): one per contact, always the same, light enough for dark text.
const TONES = [
  'bg-sky-100 text-sky-900 dark:bg-sky-900/60 dark:text-sky-100',
  'bg-emerald-100 text-emerald-900 dark:bg-emerald-900/60 dark:text-emerald-100',
  'bg-amber-100 text-amber-900 dark:bg-amber-900/60 dark:text-amber-100',
  'bg-rose-100 text-rose-900 dark:bg-rose-900/60 dark:text-rose-100',
  'bg-violet-100 text-violet-900 dark:bg-violet-900/60 dark:text-violet-100',
  'bg-teal-100 text-teal-900 dark:bg-teal-900/60 dark:text-teal-100',
];

/** The avatar colour of a contact: the same id gives the same colour everywhere. */
export function avatarTone(id: string): string {
  let h = 0;
  for (const ch of id) h = (h * 31 + (ch.codePointAt(0) ?? 0)) >>> 0;
  return TONES[h % TONES.length] as string;
}

/** "99+" once the server's count reaches its cap; the number otherwise. */
export function unreadBadge(count: number): string {
  return count >= 99 ? '99+' : String(count);
}

/**
 * One conversation of the list (spec 0039 §9): who, how long ago, the subject of an email, the
 * start of the last message (or "typing…") with how many are unread, then its chips. The open
 * one has a bar at its left; the box takes the avatar's place on hover or while selecting.
 * Everything comes with the list: no request per row.
 */
function Row({
  c,
  active,
  search,
  selected,
  selecting,
  onToggle,
  now,
}: {
  c: Conversation;
  now: Date;
  active: boolean;
  /** The address of the list, kept when a conversation opens. */
  search: InboxSearch;
  selected: boolean;
  /** Something is selected: every box shows, not only on hover (spec 0026 §9). */
  selecting: boolean;
  onToggle: (id: string, range: boolean) => void;
}) {
  const { t, i18n } = useTranslation();
  const contact = useContact(c.contactId).data;
  const name = contact ? contactDisplayName(contact) : '';
  const answered = c.lastMessageDirection === 'outgoing';
  const urgency = c.status === 'resolved' ? null : slaUrgency(c.sla, now);
  const typing = useVisitorTyping(c.id, false);
  const [menu, setMenu] = useState(false);
  const boxShown = selecting || selected;
  const waiting = c.status !== 'resolved' ? c.awaitingReplySince : null;
  const longWait = waiting !== null && now.getTime() - waiting.getTime() >= 3_600_000;
  return (
    <div
      data-conversation-id={c.id}
      className={cn(
        'group relative flex border-b transition-colors hover:bg-muted/60',
        active ? 'bg-accent/60' : selected && 'bg-muted',
      )}
    >
      {active ? <span aria-hidden="true" className="absolute inset-y-0 left-0 w-0.5 bg-primary" /> : null}
      <span className="relative flex size-12 shrink-0 items-start justify-center pt-3 pl-3">
        <Avatar
          size="lg"
          aria-hidden="true"
          className={cn('transition-opacity group-hover:opacity-0', boxShown && 'opacity-0')}
        >
          <AvatarFallback className={avatarTone(c.contactId)}>{initials(name)}</AvatarFallback>
        </Avatar>
        <span className="absolute inset-0 flex items-start justify-center pt-5 pl-3">
          <Checkbox
            checked={selected}
            aria-label={t('bulk.select', { number: c.number })}
            className={cn(
              'transition-opacity focus-visible:opacity-100 group-hover:opacity-100',
              boxShown ? 'opacity-100' : 'opacity-0',
            )}
            onClick={(e) => {
              // Controlled: the list decides, and Shift marks the range from the last one clicked.
              e.preventDefault();
              onToggle(c.id, e.shiftKey);
            }}
          />
        </span>
      </span>
      <Link
        to="/c/$conversationId"
        params={{ conversationId: c.id }}
        search={search}
        aria-current={active ? 'true' : undefined}
        className="flex min-w-0 flex-1 flex-col gap-1 py-3 pr-2 pl-3 text-sm"
        onContextMenu={(e) => {
          // A right click opens the row's actions, as in a mail client (spec 0039 §9).
          e.preventDefault();
          setMenu(true);
        }}
      >
        {/* The row is named by what it shows, after its number: an aria-label would hide the contact and the message. */}
        <span className="sr-only">{t('conversations.row.number', { number: c.number })}, </span>
        <span className="flex items-center gap-2">
          <RowChannel inboxId={c.inboxId} />
          <span className={cn('min-w-0 flex-1 truncate', c.unread ? 'font-semibold' : 'font-medium')}>
            <ContactName id={c.contactId} />
          </span>
          <PriorityMark priority={c.priority} />
          <time
            dateTime={c.lastActivityAt.toISOString()}
            className="shrink-0 text-xs tabular-nums text-muted-foreground"
          >
            {ageText(c.lastActivityAt, now, i18n.language)}
          </time>
        </span>
        {c.subject ? <span className="truncate text-xs font-medium text-foreground/80">{c.subject}</span> : null}
        <span className={cn('flex items-center gap-1 text-xs', c.unread ? 'text-foreground' : 'text-muted-foreground')}>
          {typing ? (
            <span className="truncate italic text-primary">{t('conversations.row.typing')}</span>
          ) : (
            <>
              {answered ? (
                <CornerUpLeftIcon className="size-3 shrink-0" aria-label={t('conversations.row.answered')} />
              ) : null}
              <span className="truncate">{c.lastMessagePreview || t('conversations.row.noMessages')}</span>
            </>
          )}
          {c.unreadCount > 0 ? (
            <span
              role="img"
              aria-label={
                c.unreadCount >= 99
                  ? t('conversations.row.unreadMany')
                  : t('conversations.row.unreadCount', { count: c.unreadCount })
              }
              className="ml-auto inline-flex h-5 min-w-5 shrink-0 items-center justify-center rounded-full bg-primary px-1.5 text-[11px] font-semibold tabular-nums text-primary-foreground"
            >
              {unreadBadge(c.unreadCount)}
            </span>
          ) : c.unread ? (
            <span
              role="img"
              aria-label={t('conversations.row.unread')}
              className="ml-auto size-2 shrink-0 rounded-full bg-primary"
            />
          ) : null}
        </span>
        <span className="flex flex-wrap items-center gap-1 text-xs text-muted-foreground">
          <span className="tabular-nums">#{c.number}</span>
          {waiting ? (
            <span
              className={cn('inline-flex items-center gap-0.5', longWait && 'font-medium text-warning')}
              title={t('conversations.row.awaiting', { age: ageText(waiting, now, i18n.language) })}
            >
              <HourglassIcon className="size-3" aria-hidden="true" />
              <span className="sr-only">
                {t('conversations.row.awaiting', { age: ageText(waiting, now, i18n.language) })}
              </span>
              <span aria-hidden="true">{ageText(waiting, now, i18n.language)}</span>
            </span>
          ) : null}
          {urgency ? <SlaChip urgency={urgency} now={now} /> : null}
          {c.assistant ? (
            <Badge variant="outline" title={t('ai.thread.chipLabel')} data-testid="assistant-chip">
              <span aria-hidden="true">{t('ai.thread.chip')}</span>
              <span className="sr-only">{t('ai.thread.chipLabel')}</span>
            </Badge>
          ) : null}
          {c.teamId ? <TeamLabel id={c.teamId} /> : null}
          {c.status === 'resolved' ? <Badge variant="outline">{t(`conversations.status.${c.status}`)}</Badge> : null}
          {c.tags.slice(0, 3).map((tag) => (
            <Badge key={tag} variant="secondary">
              {tag}
            </Badge>
          ))}
          {c.tags.length > 3 ? <span>+{c.tags.length - 3}</span> : null}
        </span>
        {c.assigneeId === null && c.status === 'open' && c.waitingReason ? (
          <span className="text-xs text-muted-foreground">
            {t('assignment.waiting.label', { reason: t(`assignment.waiting.${c.waitingReason}`) })}
          </span>
        ) : null}
      </Link>
      <span className="flex shrink-0 items-start pt-2 pr-2">
        <RowMenu c={c} search={search} open={menu} onOpenChange={setMenu} />
      </span>
    </div>
  );
}

export function ConversationList({
  filter,
  team,
  search,
  advanced,
  activeId,
  selected = [],
  onToggle = () => undefined,
}: {
  filter: ConversationFilter;
  team: TeamScope | null;
  search: InboxSearch;
  /** The filter of spec 0038 as JSON, as the address has it. */
  advanced?: string;
  activeId: string | null;
  /** The marked conversations (spec 0026). */
  selected?: readonly string[];
  /** A box was clicked; `range` when Shift was held. */
  onToggle?: (id: string, range: boolean) => void;
}) {
  const { t } = useTranslation();
  const q = useConversationList(filter, team, advanced);
  const now = useMinuteClock();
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
  const all = q.data.pages.flatMap((p) => p.items);
  // The at-risk view is ordered by the deadline that comes first (spec 0034 §9).
  const items = filter === 'at_risk' ? [...all].sort((a, b) => slaDeadline(a.sla) - slaDeadline(b.sla)) : all;
  const marked = new Set(selected);
  if (items.length === 0) {
    return (
      <Empty>
        <EmptyHeader>
          <EmptyMedia variant="icon">
            <InboxIcon aria-hidden="true" />
          </EmptyMedia>
          <EmptyTitle>
            {t(
              filter === 'open' && team === null && !advanced
                ? 'conversations.inbox.empty'
                : 'conversations.inbox.emptyFilter',
            )}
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
      estimate={100}
      label={t('conversations.inbox.title')}
      render={(c) => (
        <Row
          c={c}
          now={now}
          active={c.id === activeId}
          search={search}
          selected={marked.has(c.id)}
          selecting={marked.size > 0}
          onToggle={onToggle}
        />
      )}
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
