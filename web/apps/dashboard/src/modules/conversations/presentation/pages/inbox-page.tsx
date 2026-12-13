import { AppColumns } from '@omni/ui/components/app-columns';
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@omni/ui/components/empty';
import { useNavigate, useParams } from '@tanstack/react-router';
import { MessageSquareIcon } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { type ConversationFilter, lastContactSeq } from '../../domain/conversation';
import { NotFoundError } from '../../domain/errors';
import { neighbor, shortcutFor } from '../../domain/shortcuts';
import { Composer } from '../components/composer';
import { ShortcutsHelp } from '../components/shortcuts-help';
import { Thread } from '../components/thread';
import { useMarkRead, useSendMessage } from '../hooks/mutations';
import { useConversation, useConversationList, useThread } from '../hooks/queries';
import { useRealtime } from '../hooks/realtime';
import { ContactPanel } from './contact-panel';
import { ConversationHeader } from './conversation-header';
import { ConversationList, FilterBar } from './conversation-list';
import { InboxCommands } from './inbox-commands';

function OpenConversation({ id }: { id: string }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const conv = useConversation(id);
  const thread = useThread(id);
  const send = useSendMessage(id);
  const { mutate: markRead } = useMarkRead(id);
  const newest = thread.messages.at(-1)?.seq ?? 0;
  const unread = conv.data?.unread ?? false;

  // Reading what is on screen marks it read; only when something is unread, so it never loops.
  useEffect(() => {
    if (unread && newest > 0) markRead(newest);
  }, [unread, newest, markRead]);

  if (conv.isError) {
    return (
      <p role="alert" className="p-6 text-sm">
        {conv.error instanceof NotFoundError ? t('conversations.thread.notFound') : t('conversations.thread.loadError')}
      </p>
    );
  }
  if (!conv.data)
    return <Thread messages={[]} loading hasOlder={false} loadingOlder={false} onOlder={() => undefined} />;
  const c = conv.data;
  const hint =
    c.status === 'resolved'
      ? t('conversations.composer.resolvedHint')
      : c.assigneeId === null
        ? t('conversations.composer.claimHint')
        : null;
  return (
    <>
      <ConversationHeader c={c} onBack={() => void navigate({ to: '/' })} />
      <Thread
        messages={thread.messages}
        loading={thread.isPending}
        hasOlder={thread.hasNextPage}
        loadingOlder={thread.isFetchingNextPage}
        onOlder={() => void thread.fetchNextPage()}
      />
      <Composer lastSeenSeq={lastContactSeq(thread.messages)} disabledHint={hint} send={(m) => send.mutateAsync(m)} />
    </>
  );
}

function ConversationContact({ id }: { id: string }) {
  const conv = useConversation(id).data;
  return conv ? <ContactPanel contactId={conv.contactId} /> : null;
}

/** The inbox: filters and list on the left, the open conversation on the right (spec 0015). */
export function InboxPage() {
  const { t } = useTranslation();
  useDocumentTitle('conversations.inbox.title');
  const params = useParams({ strict: false }) as { conversationId?: string };
  const id = params.conversationId ?? null;
  const [filter, setFilter] = useState<ConversationFilter>('open');
  const live = useRealtime();
  const navigate = useNavigate();
  const [palette, setPalette] = useState(false);
  const [help, setHelp] = useState(false);
  // Same query as the list, so it costs nothing: j/k move through what the list shows.
  const ids = useConversationList(filter).data?.pages.flatMap((p) => p.items.map((c) => c.id)) ?? [];
  const move = useCallback(
    (direction: 1 | -1) => {
      const next = neighbor(ids, id, direction);
      if (next && next !== id) void navigate({ to: '/c/$conversationId', params: { conversationId: next } });
    },
    [ids, id, navigate],
  );
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = e.target instanceof HTMLElement ? e.target : null;
      const typing = !!el && (el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName));
      const action = shortcutFor({ key: e.key, ctrlKey: e.ctrlKey, metaKey: e.metaKey, altKey: e.altKey, typing });
      if (!action) return;
      e.preventDefault();
      if (action === 'palette') setPalette(true);
      else if (action === 'help') setHelp(true);
      else move(action === 'next' ? 1 : -1);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [move]);
  return (
    <>
      <AppColumns
        open={id !== null}
        panel={id ? <ConversationContact id={id} /> : undefined}
        list={
          <>
            <h1 className="border-b p-4 text-base font-semibold">{t('conversations.inbox.title')}</h1>
            <FilterBar value={filter} onChange={setFilter} />
            {live === 'reconnecting' ? (
              <p role="status" className="border-b bg-muted px-3 py-1 text-xs text-muted-foreground">
                {t('conversations.inbox.reconnecting')}
              </p>
            ) : null}
            <ConversationList filter={filter} activeId={id} />
          </>
        }
      >
        {id ? (
          <OpenConversation key={id} id={id} />
        ) : (
          <Empty>
            <EmptyHeader>
              <EmptyMedia variant="icon">
                <MessageSquareIcon aria-hidden="true" />
              </EmptyMedia>
              <EmptyTitle>{t('conversations.inbox.pick')}</EmptyTitle>
              <EmptyDescription>{t('conversations.inbox.pickDescription')}</EmptyDescription>
            </EmptyHeader>
          </Empty>
        )}
      </AppColumns>
      <InboxCommands
        open={palette}
        onOpenChange={setPalette}
        conversationId={id}
        onFilter={setFilter}
        onMove={move}
        onHelp={() => setHelp(true)}
      />
      <ShortcutsHelp open={help} onOpenChange={setHelp} />
    </>
  );
}
