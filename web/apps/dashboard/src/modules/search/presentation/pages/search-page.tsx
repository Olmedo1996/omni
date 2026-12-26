import { Button } from '@omni/ui/components/button';
import { Input } from '@omni/ui/components/input';
import { PageContainer } from '@omni/ui/components/page-header';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@omni/ui/components/select';
import { Skeleton } from '@omni/ui/components/skeleton';
import { useNavigate, useSearch } from '@tanstack/react-router';
import { SearchIcon, XIcon } from 'lucide-react';
import { type KeyboardEvent, type ReactNode, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useInboxes } from '@/modules/inboxes';
import { useActiveTenant } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { RateLimitedError, SearchTimeoutError } from '../../domain/errors';
import {
  type Filters,
  hasFilters,
  KINDS,
  type Kind,
  LIMITS,
  RANGES,
  SENDERS,
  type SectionError,
  STATUSES,
  searchable,
} from '../../domain/search';
import { ContactRow, ConversationRow, type InboxLabel, MessageRow } from '../components/results';
import { useContacts, useConversations, useMessages, useOverview } from '../hooks/queries';
import type { SearchParams } from '../routes';
import { clearRecent, readRecent, saveRecent } from '../view-models/recent';

loadLazyTexts();

const ANY = 'any';

/** The search screen (spec 0032 §9): one box, tabs by kind, filters in the address. */
export function SearchPage() {
  const { t, i18n } = useTranslation();
  const params = useSearch({ strict: false }) as SearchParams;
  const navigate = useNavigate();
  const tenantId = useActiveTenant().data?.id;
  // Archived inboxes too: their old conversations still show up in results.
  const inboxes = useInboxes(true).data;
  const [typed, setTyped] = useState(params.q ?? '');
  const [q, setQ] = useState(searchable(params.q ?? ''));
  const [recent, setRecent] = useState<string[]>([]);
  const [focused, setFocused] = useState(false);
  const box = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  // The delayed close of the suggestions on blur, cancelled when the page goes away: the timer
  // must not set state after the page (or a test's window) is gone.
  const blurTimer = useRef<number | undefined>(undefined);
  useEffect(() => () => window.clearTimeout(blurTimer.current), []);
  const tab: Kind = params.tab ?? 'all';
  const filters: Filters = useMemo(
    () => ({
      range: params.range ?? 'any',
      inboxIds: params.inbox ?? [],
      from: params.from ?? null,
      statuses: params.status ?? [],
    }),
    [params.range, params.inbox, params.from, params.status],
  );

  useEffect(() => setRecent(readRecent(tenantId)), [tenantId]);
  useEffect(() => box.current?.focus(), []);

  // The search starts a moment after the last key (§4), and the address follows it.
  useEffect(() => {
    const id = window.setTimeout(() => {
      const next = searchable(typed);
      setQ(next);
      if (next !== (params.q ?? '')) {
        void navigate({ to: '/search', search: (s: SearchParams) => ({ ...s, q: next || undefined }), replace: true });
      }
      if (next) setRecent(saveRecent(tenantId, next));
    }, LIMITS.debounceMs);
    return () => window.clearTimeout(id);
  }, [typed, navigate, params.q, tenantId]);

  const setParams = (patch: Partial<SearchParams>) =>
    void navigate({ to: '/search', search: (s: SearchParams) => ({ ...s, ...patch }), replace: true });

  const inboxLabel = (id: string): InboxLabel | undefined => {
    const inbox = inboxes?.find((x) => x.id === id);
    return inbox ? { name: inbox.name, provider: inbox.connection?.provider } : undefined;
  };
  const date = useMemo(
    () => new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' }),
    [i18n.language],
  );
  const when = (iso: string) => (iso ? date.format(new Date(iso)) : '');

  // Arrows move between results, Enter opens one (it is a link).
  const onListKey = (e: KeyboardEvent) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    const items = [...(list.current?.querySelectorAll<HTMLElement>('[data-result]') ?? [])];
    const at = items.indexOf(document.activeElement as HTMLElement);
    const next = e.key === 'ArrowDown' ? Math.min(items.length - 1, at + 1) : Math.max(0, at - 1);
    items[next]?.focus();
    e.preventDefault();
  };

  return (
    <PageContainer>
      <div className="mx-auto flex w-full max-w-3xl flex-col gap-4">
        <h1 className="font-semibold text-xl">{t('search.title')}</h1>
        <div className="relative">
          <SearchIcon aria-hidden className="absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            ref={box}
            type="search"
            aria-label={t('search.boxLabel')}
            placeholder={t('search.placeholder')}
            className="h-11 pr-10 pl-9 text-base"
            value={typed}
            maxLength={LIMITS.maxChars}
            onChange={(e) => setTyped(e.target.value)}
            onFocus={() => {
              window.clearTimeout(blurTimer.current);
              setFocused(true);
            }}
            onBlur={() => {
              blurTimer.current = window.setTimeout(() => setFocused(false), 150);
            }}
            onKeyDown={(e) => {
              if (e.key === 'Escape') box.current?.blur();
              if (e.key === 'ArrowDown') {
                list.current?.querySelector<HTMLElement>('[data-result]')?.focus();
                e.preventDefault();
              }
            }}
          />
          {typed && (
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="absolute top-1/2 right-1 -translate-y-1/2"
              aria-label={t('search.clear')}
              onClick={() => {
                setTyped('');
                box.current?.focus();
              }}
            >
              <XIcon aria-hidden className="size-4" />
            </Button>
          )}
          {focused && !typed && (
            <Recent
              items={recent}
              onPick={(r) => setTyped(r)}
              onClear={() => {
                clearRecent(tenantId);
                setRecent([]);
              }}
            />
          )}
        </div>

        <div role="tablist" aria-label={t('search.title')} className="flex gap-1 overflow-x-auto border-b">
          {KINDS.map((k) => (
            <button
              key={k}
              type="button"
              role="tab"
              aria-selected={tab === k}
              onClick={() => setParams({ tab: k === 'all' ? undefined : k })}
              className={`shrink-0 border-b-2 px-3 py-2 text-sm ${
                tab === k ? 'border-primary font-medium' : 'border-transparent text-muted-foreground'
              }`}
            >
              {t(`search.tabs.${k}`)}
            </button>
          ))}
        </div>

        {(tab === 'messages' || tab === 'conversations') && (
          <FiltersRow
            tab={tab}
            filters={filters}
            inboxes={inboxes?.map((x) => ({ id: x.id, name: x.name })) ?? []}
            onChange={setParams}
          />
        )}

        {/* biome-ignore lint/a11y/noStaticElementInteractions: arrow keys move between the links inside */}
        <div ref={list} onKeyDown={onListKey} className="flex flex-col gap-4">
          {!q ? (
            <p className="text-muted-foreground text-sm">{t('search.hint')}</p>
          ) : tab === 'all' ? (
            <AllTab q={q} inboxLabel={inboxLabel} when={when} onSeeAll={(k) => setParams({ tab: k })} />
          ) : tab === 'messages' ? (
            <MessagesTab
              q={q}
              filters={filters}
              inboxLabel={inboxLabel}
              when={when}
              onClear={() => setParams(clearedFilters)}
            />
          ) : tab === 'conversations' ? (
            <ConversationsTab
              q={q}
              filters={filters}
              inboxLabel={inboxLabel}
              when={when}
              onClear={() => setParams(clearedFilters)}
            />
          ) : (
            <ContactsTab q={q} />
          )}
        </div>
      </div>
    </PageContainer>
  );
}

const clearedFilters: Partial<SearchParams> = {
  range: undefined,
  inbox: undefined,
  from: undefined,
  status: undefined,
};

function Recent({ items, onPick, onClear }: { items: string[]; onPick: (q: string) => void; onClear: () => void }) {
  const { t } = useTranslation();
  return (
    <div className="absolute top-full z-10 mt-1 w-full rounded-lg border bg-popover p-2 shadow-md">
      <div className="flex items-center justify-between px-2 pb-1 text-muted-foreground text-xs">
        <span>{t('search.recent.title')}</span>
        {items.length > 0 && (
          <button type="button" className="underline" onMouseDown={(e) => e.preventDefault()} onClick={onClear}>
            {t('search.recent.clear')}
          </button>
        )}
      </div>
      {items.length === 0 ? (
        <p className="px-2 py-1 text-muted-foreground text-sm">{t('search.recent.none')}</p>
      ) : (
        <ul>
          {items.map((r) => (
            <li key={r}>
              <button
                type="button"
                className="w-full rounded-md px-2 py-1.5 text-left text-sm hover:bg-muted"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => onPick(r)}
              >
                {r}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function FiltersRow({
  tab,
  filters,
  inboxes,
  onChange,
}: {
  tab: 'messages' | 'conversations';
  filters: Filters;
  inboxes: { id: string; name: string }[];
  onChange: (patch: Partial<SearchParams>) => void;
}) {
  const { t } = useTranslation();
  const pick = (
    label: string,
    value: string,
    options: { value: string; label: string }[],
    set: (v: string) => void,
  ) => (
    <Select value={value} onValueChange={set}>
      <SelectTrigger aria-label={label} className="h-8 w-auto gap-1 text-xs">
        <SelectValue />
      </SelectTrigger>
      <SelectContent position="popper">
        {options.map((o) => (
          <SelectItem key={o.value} value={o.value}>
            {o.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
  return (
    <fieldset className="flex flex-wrap gap-2">
      <legend className="sr-only">{t('search.filters.label')}</legend>
      {pick(
        t('search.filters.date'),
        filters.range,
        RANGES.map((r) => ({ value: r, label: t(`search.filters.ranges.${r}`) })),
        (v) => onChange({ range: v === ANY ? undefined : (v as Filters['range']) }),
      )}
      {pick(
        t('search.filters.inbox'),
        filters.inboxIds[0] ?? ANY,
        [{ value: ANY, label: t('search.filters.anyInbox') }, ...inboxes.map((x) => ({ value: x.id, label: x.name }))],
        (v) => onChange({ inbox: v === ANY ? undefined : [v] }),
      )}
      {tab === 'messages' &&
        pick(
          t('search.filters.from'),
          filters.from ?? ANY,
          [
            { value: ANY, label: t('search.filters.anySender') },
            ...SENDERS.map((s) => ({ value: s, label: t(`search.filters.senders.${s}`) })),
          ],
          (v) => onChange({ from: v === ANY ? undefined : (v as Filters['from'] & string) }),
        )}
      {pick(
        t('search.filters.status'),
        filters.statuses[0] ?? ANY,
        [
          { value: ANY, label: t('search.filters.status') },
          ...STATUSES.map((s) => ({ value: s, label: t(`search.filters.statuses.${s}`) })),
        ],
        (v) => onChange({ status: v === ANY ? undefined : [v as Filters['statuses'][number]] }),
      )}
    </fieldset>
  );
}

function Loading() {
  const { t } = useTranslation();
  return (
    <div role="status" aria-busy="true" aria-label={t('search.loading')} className="flex flex-col gap-2">
      <Skeleton className="h-12 w-full" />
      <Skeleton className="h-12 w-full" />
      <Skeleton className="h-12 w-4/5" />
    </div>
  );
}

function Problem({ error, onRetry }: { error: unknown; onRetry: () => void }) {
  const { t } = useTranslation();
  const text =
    error instanceof SearchTimeoutError || error === 'timeout'
      ? t('search.timeout')
      : error instanceof RateLimitedError
        ? t('search.rateLimited')
        : t('search.error');
  return (
    <div role="alert" className="flex items-center justify-between gap-2 rounded-lg border p-3 text-sm">
      <span>{text}</span>
      <Button type="button" size="sm" variant="outline" onClick={onRetry}>
        {t('search.retry')}
      </Button>
    </div>
  );
}

function Empty({ filtered, onClear }: { filtered: boolean; onClear?: () => void }) {
  const { t } = useTranslation();
  return (
    <div className="flex items-center gap-2 text-muted-foreground text-sm">
      <span>{filtered ? t('search.emptyFiltered') : t('search.empty')}</span>
      {filtered && onClear && (
        <Button type="button" size="sm" variant="link" onClick={onClear}>
          {t('search.clearFilters')}
        </Button>
      )}
    </div>
  );
}

interface Paged<T> {
  data?: { pages: { items: T[] }[] };
  isPending: boolean;
  isError: boolean;
  error: unknown;
  hasNextPage: boolean;
  isFetchingNextPage: boolean;
  fetchNextPage: () => unknown;
  refetch: () => unknown;
}

function PagedList<T>({
  query,
  filtered,
  onClear,
  row,
}: {
  query: Paged<T>;
  filtered: boolean;
  onClear?: () => void;
  row: (item: T) => ReactNode;
}) {
  const { t } = useTranslation();
  if (query.isPending) return <Loading />;
  if (query.isError) return <Problem error={query.error} onRetry={() => void query.refetch()} />;
  const items = query.data?.pages.flatMap((p) => p.items) ?? [];
  if (items.length === 0) return <Empty filtered={filtered} onClear={onClear} />;
  return (
    <>
      <ul className="flex flex-col">
        {items.map((item, i) => (
          // biome-ignore lint/suspicious/noArrayIndexKey: pages only grow at the end
          <li key={i}>{row(item)}</li>
        ))}
      </ul>
      {query.hasNextPage && (
        <Button
          type="button"
          variant="outline"
          disabled={query.isFetchingNextPage}
          onClick={() => void query.fetchNextPage()}
        >
          {t('search.more')}
        </Button>
      )}
    </>
  );
}

interface TabProps {
  q: string;
  inboxLabel: (id: string) => InboxLabel | undefined;
  when: (iso: string) => string;
}

function MessagesTab({ q, filters, inboxLabel, when, onClear }: TabProps & { filters: Filters; onClear: () => void }) {
  const query = useMessages(q, filters, true);
  return (
    <PagedList
      query={query}
      filtered={hasFilters(filters)}
      onClear={onClear}
      row={(m) => <MessageRow hit={m} inbox={inboxLabel(m.inboxId)} when={when(m.createdAt)} />}
    />
  );
}

function ConversationsTab({
  q,
  filters,
  inboxLabel,
  when,
  onClear,
}: TabProps & { filters: Filters; onClear: () => void }) {
  const { t } = useTranslation();
  const query = useConversations(q, filters, true);
  return (
    <PagedList
      query={query}
      filtered={hasFilters(filters)}
      onClear={onClear}
      row={(c) => (
        <ConversationRow
          hit={c}
          inbox={inboxLabel(c.inboxId)}
          status={t(`search.filters.statuses.${c.status}`)}
          when={when(c.lastActivityAt)}
        />
      )}
    />
  );
}

function ContactsTab({ q }: { q: string }) {
  const query = useContacts(q, true);
  return <PagedList query={query} filtered={false} row={(c) => <ContactRow hit={c} />} />;
}

/** The first results of each kind, each with its own error so one kind does not hide the rest. */
function AllTab({ q, inboxLabel, when, onSeeAll }: TabProps & { onSeeAll: (k: Exclude<Kind, 'all'>) => void }) {
  const { t } = useTranslation();
  const query = useOverview(q, true);
  if (query.isPending) return <Loading />;
  if (query.isError) return <Problem error={query.error} onRetry={() => void query.refetch()} />;
  const o = query.data;
  const sections = [o.conversations, o.messages, o.contacts];
  if (sections.every((s) => s.items.length === 0 && !s.error)) return <Empty filtered={false} />;
  const section = (
    kind: Exclude<Kind, 'all'>,
    s: { items: unknown[]; nextCursor: string | null; error: SectionError | null },
    rows: ReactNode,
  ) =>
    s.items.length === 0 && !s.error ? null : (
      <section aria-labelledby={`search-${kind}`} className="flex flex-col gap-1">
        <div className="flex items-center justify-between">
          <h2 id={`search-${kind}`} className="font-medium text-muted-foreground text-sm">
            {t(`search.tabs.${kind}`)}
          </h2>
          {s.nextCursor && (
            <Button type="button" variant="link" size="sm" onClick={() => onSeeAll(kind)}>
              {t('search.seeAll')}
            </Button>
          )}
        </div>
        {s.error ? <Problem error={s.error} onRetry={() => void query.refetch()} /> : <ul>{rows}</ul>}
      </section>
    );
  return (
    <>
      {section(
        'conversations',
        o.conversations,
        o.conversations.items.map((c) => (
          <li key={c.id}>
            <ConversationRow
              hit={c}
              inbox={inboxLabel(c.inboxId)}
              status={t(`search.filters.statuses.${c.status}`)}
              when={when(c.lastActivityAt)}
            />
          </li>
        )),
      )}
      {section(
        'messages',
        o.messages,
        o.messages.items.map((m) => (
          <li key={m.id}>
            <MessageRow hit={m} inbox={inboxLabel(m.inboxId)} when={when(m.createdAt)} />
          </li>
        )),
      )}
      {section(
        'contacts',
        o.contacts,
        o.contacts.items.map((c) => (
          <li key={c.id}>
            <ContactRow hit={c} />
          </li>
        )),
      )}
    </>
  );
}
