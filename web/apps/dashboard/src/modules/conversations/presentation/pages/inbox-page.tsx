import { AppColumns } from '@omni/ui/components/app-columns';
import { Button } from '@omni/ui/components/button';
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from '@omni/ui/components/empty';
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@omni/ui/components/sheet';
import { useBelowLg } from '@omni/ui/hooks/use-narrow';
import { Link, useNavigate, useParams, useSearch } from '@tanstack/react-router';
import { AlertTriangleIcon, MessageSquareIcon } from 'lucide-react';
import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { ComposerAiMenu, FileReading } from '@/modules/ai';
import { useContact } from '@/modules/contacts';
import { useCurrentUser } from '@/modules/identity';
import { useInbox, useInboxes } from '@/modules/inboxes';
import { RedactMessageDialog, useKindsText } from '@/modules/privacy';
import {
  buildReplyValues,
  ComposerReplyMenu,
  SaveReplyDialog,
  useSignature,
  useUnresolvedLabels,
} from '@/modules/replies';
import { useTeams } from '@/modules/teams';
import { useActiveTenant, useCan } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';
import { isNextOnResolve } from '@/shared/preferences/next-on-resolve';
import { useShowActivity } from '@/shared/preferences/show-activity';

import {
  type BulkAction,
  type BulkActionType,
  EMPTY_SELECTION,
  keepVisible,
  leavesList,
  nextOpen,
  type Selection,
  selectRange,
  toggle,
} from '../../domain/bulk';
import {
  type Conversation,
  type ConversationFilter,
  canDeleteMessage,
  canEditMessage,
  type EmailDefaults,
  emailDefaults,
  type InboxSearch,
  lastContactSeq,
  type Message,
  type OutgoingMessage,
  parseTeamScope,
  type ReplyDraft,
  replyDraft,
  type TeamScope,
  teamScopeParam,
  windowAt,
} from '../../domain/conversation';
import { NotFoundError } from '../../domain/errors';
import { FORMATTING_PROVIDERS } from '../../domain/format';
import { reactionMode } from '../../domain/reactions';
import { neighbor, shortcutFor } from '../../domain/shortcuts';
import { type ComposeRequest, Composer } from '../components/composer';
import { ShortcutsHelp } from '../components/shortcuts-help';
import { senderName, Thread } from '../components/thread';
import { useComposerOffer } from '../hooks/composer-offer';
import { useMentionables, usePeopleNames } from '../hooks/mentionables';
import {
  useDeleteMessage,
  useEditMessage,
  useMarkRead,
  useRedactMessage,
  useReplyComment,
  useSendMessage,
  useSetCommentHidden,
  useSetReaction,
  useUploadFile,
} from '../hooks/mutations';
import { useActivity, useConversation, useConversationList, useFileSettings, useThread } from '../hooks/queries';
import { useRealtime } from '../hooks/realtime';
import { useSchedule } from '../hooks/scheduled';
import { useAgentTyping } from '../hooks/typing';
import { errorMessage } from '../view-models/messages';
import { AdvancedFilter } from './advanced-filter';
import { BulkBar, type BulkCommand } from './bulk-bar';
import { ContactPanel } from './contact-panel';
import { ConversationHeader } from './conversation-header';
import { useConversationKeys } from './conversation-keys';
import { ConversationList, FilterBar } from './conversation-list';
import { InboxCommands } from './inbox-commands';
import { MessageVersions } from './message-versions';
import { ResolvePromptHost } from './resolve-prompt-host';
import { ScheduledPanel } from './scheduled-panel';
import { TemplatePicker } from './template-picker';
import { VisitorPresence } from './visitor-presence';

// The canned replies and macros texts (spec 0024) load with the inbox, not with the app.
loadLazyTexts();

// The original of a mail loads only when the agent opens it (spec 0035).
const EmailOriginal = lazy(() => import('./email-original').then((m) => ({ default: m.EmailOriginal })));

/**
 * The composer of the open conversation, with the `/` menu of canned replies: the variables are
 * filled with what the app already knows of the contact, the inbox and who writes (spec 0024 §4).
 */
function ReplyingComposer({
  c,
  lastSeenSeq,
  hint,
  openReplies,
  compose,
  send,
  emailDefaults,
  replyTo,
  onCancelReply,
}: {
  c: Conversation;
  lastSeenSeq: number;
  emailDefaults: EmailDefaults | null;
  hint: string | null;
  openReplies: number;
  compose: ComposeRequest | undefined;
  send: (m: OutgoingMessage) => Promise<unknown>;
  replyTo: { draft: ReplyDraft; name: string } | null;
  onCancelReply: () => void;
}) {
  const contact = useContact(c.contactId).data;
  const inbox = useInbox(c.inboxId).data;
  const me = useCurrentUser().data;
  const unresolved = useUnresolvedLabels();
  const signature = useSignature().data;
  const typing = useAgentTyping(c.id, c.channel?.typing === true);
  const fileSettings = useFileSettings().data;
  const upload = useUploadFile(c.id);
  const mentionables = useMentionables(c.inboxId);
  const offer = useComposerOffer(c.id);
  const schedule = useSchedule(c.id);
  const values = buildReplyValues({
    contactName: contact?.name,
    contactEmail: contact?.email,
    contactPhone: contact?.phone,
    agentName: me?.displayName,
    inboxName: inbox?.name,
    number: c.number,
  });
  return (
    <>
      <ScheduledPanel c={c} me={me?.id ?? null} />
      <Composer
        lastSeenSeq={lastSeenSeq}
        disabledHint={hint}
        window={c.replyWindow}
        channel={c.channel}
        templatePicker={(p) => <TemplatePicker inboxId={c.inboxId} {...p} />}
        replyMenu={(p) => <ComposerReplyMenu values={values} {...p} />}
        aiMenu={(p) => <ComposerAiMenu conversationId={c.id} {...p} />}
        unresolved={unresolved}
        openReplies={openReplies}
        compose={compose}
        send={(m) => {
          typing.stop();
          return send(m);
        }}
        onTyping={typing.typing}
        files={fileSettings?.enabled ? { maxBytes: fileSettings.maxBytes, upload } : undefined}
        mentionables={mentionables}
        emailDefaults={emailDefaults}
        draftKey={me ? `${me.id}:${c.id}` : undefined}
        formatting={FORMATTING_PROVIDERS.includes(inbox?.connection.provider ?? '')}
        offer={offer}
        replyTo={replyTo}
        onCancelReply={onCancelReply}
        signature={signature}
        schedule={(m) => schedule.mutateAsync(m)}
      />
    </>
  );
}

function OpenConversation({
  id,
  search,
  openReplies,
  compose,
  onResolved,
  onContact,
}: {
  id: string;
  /** The address of the list, kept when going back to it. */
  search: InboxSearch;
  openReplies: number;
  compose: ComposeRequest | undefined;
  onResolved: () => void;
  onContact?: () => void;
}) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const conv = useConversation(id);
  const thread = useThread(id);
  const activity = useActivity(id).data;
  const [showActivity, setShowActivity] = useShowActivity();
  const send = useSendMessage(id);
  const fileSettings = useFileSettings().data;
  const people = usePeopleNames();
  const me = useCurrentUser().data?.id ?? null;
  const teamList = useTeams().data;
  const teams = useMemo(() => new Map((teamList ?? []).map((team) => [team.id, team.name])), [teamList]);
  const [replyBody, setReplyBody] = useState<string | null>(null);
  // The message the composer answers (spec 0055); kept per conversation.
  const [quoting, setQuoting] = useState<{ conversation: string; draft: ReplyDraft } | null>(null);
  const [notice, setNotice] = useState('');
  const kindsText = useKindsText();
  const focusId = (useSearch({ strict: false }) as { msg?: string }).msg;
  const { mutate: markRead } = useMarkRead(id);
  const { mutate: setReaction } = useSetReaction(id);
  const editMessage = useEditMessage(id);
  const { mutate: deleteMessage } = useDeleteMessage(id);
  const redactMessage = useRedactMessage(id);
  const canRedact = useCan('messages.redact');
  // The message whose data the person hides by hand (spec 0066 §4.5), kept per conversation.
  const [redacting, setRedacting] = useState<{ conversation: string; m: Message } | null>(null);
  const replyComment = useReplyComment(id);
  const { mutate: setCommentHidden } = useSetCommentHidden(id);
  const admin = useActiveTenant().data?.role === 'admin';
  const newest = thread.messages.at(-1)?.seq ?? 0;
  const unread = conv.data?.unread ?? false;

  // Reading what is on screen marks it read; only when something is unread, so it never loops.
  useEffect(() => {
    if (unread && newest > 0) markRead(newest);
  }, [unread, newest, markRead]);

  if (conv.isError) {
    const missing = conv.error instanceof NotFoundError;
    return (
      <Empty role="alert">
        <EmptyHeader>
          <EmptyMedia variant="icon">
            <AlertTriangleIcon aria-hidden="true" />
          </EmptyMedia>
          <EmptyTitle>{missing ? t('conversations.thread.notFound') : t('conversations.thread.loadError')}</EmptyTitle>
        </EmptyHeader>
        {missing ? (
          <Button type="button" variant="outline" size="sm" onClick={() => void navigate({ to: '/', search })}>
            {t('conversations.thread.back')}
          </Button>
        ) : (
          <Button type="button" variant="outline" size="sm" onClick={() => void conv.refetch()}>
            {t('common.retry')}
          </Button>
        )}
      </Empty>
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
      <ConversationHeader
        c={c}
        onBack={() => void navigate({ to: '/', search })}
        onContact={onContact}
        onResolved={onResolved}
        showActivity={showActivity}
        onShowActivity={setShowActivity}
      />
      <Thread
        messages={thread.messages}
        loading={thread.isPending}
        hasOlder={thread.hasNextPage}
        loadingOlder={thread.isFetchingNextPage}
        onOlder={() => void thread.fetchNextPage()}
        tilesUrl={fileSettings?.mapTilesUrl ?? ''}
        settingsLink={<FileKindsLink inboxId={c.inboxId} />}
        people={people}
        teams={teams}
        me={me}
        emailOriginal={(m) => (
          <Suspense fallback={null}>
            <EmailOriginal conversationId={m.conversationId} messageId={m.id} from={m.email?.from ?? ''} />
          </Suspense>
        )}
        activity={activity}
        showActivity={showActivity}
        focusId={focusId}
        onSaveReply={setReplyBody}
        onReply={(m) => setQuoting({ conversation: id, draft: replyDraft(m) })}
        fileExtra={(f) => <FileReading conversationId={c.id} attachmentId={f.id} fileKind={f.kind} />}
        changes={{
          canEdit: (m) => canEditMessage(m, me, c.channel, new Date()),
          canDelete: (m) => canDeleteMessage(m, me, admin, c.channel, new Date()),
          onEdit: async (m, body) => {
            try {
              await editMessage.mutateAsync({
                messageId: m.id,
                edit: { body, format: m.format, editVersion: m.editVersion ?? 1 },
              });
              setNotice(t('conversations.changes.saved'));
            } catch (err) {
              setNotice(errorMessage(t, err));
              throw err;
            }
          },
          onDelete: (m) =>
            deleteMessage(m.id, {
              onSuccess: () => setNotice(t('conversations.changes.deleted')),
              onError: (err) => setNotice(errorMessage(t, err)),
            }),
          versions: (m) => <MessageVersions conversationId={c.id} messageId={m.id} />,
          seesRetracted: admin,
          onStartRedact: canRedact ? (m) => setRedacting({ conversation: id, m }) : undefined,
        }}
        comments={{
          onReply: async (m, kind, body, clientId) => {
            try {
              await replyComment.mutateAsync({ messageId: m.id, kind, body, clientId });
              setNotice(t('comments.sent'));
            } catch (err) {
              setNotice(errorMessage(t, err));
              throw err;
            }
          },
          onHide: (m, hidden) =>
            setCommentHidden(
              { messageId: m.id, hidden },
              {
                onSuccess: () => setNotice(hidden ? t('comments.hiddenDone') : t('comments.shownDone')),
                onError: (err) => setNotice(errorMessage(t, err)),
              },
            ),
        }}
        reactions={{
          mode: (m) =>
            reactionMode(
              m,
              { reactions: c.channel?.reactions === true, maxAgeDays: c.channel?.reactionMaxAgeDays ?? null },
              windowAt(c.replyWindow, new Date()),
              new Date(),
            ),
          onReact: (m, emoji) =>
            setReaction({ messageId: m.id, emoji }, { onError: () => setNotice(t('conversations.reactions.error')) }),
        }}
      />
      <RedactMessageDialog
        text={redacting?.conversation === id ? redacting.m.body : ''}
        files={
          redacting?.conversation === id ? redacting.m.attachments.map((f) => ({ id: f.id, name: f.filename })) : []
        }
        open={redacting?.conversation === id}
        onOpenChange={(open) => (open ? undefined : setRedacting(null))}
        onRedact={async (choice) => {
          if (!redacting) return;
          try {
            await redactMessage.mutateAsync({ messageId: redacting.m.id, redaction: choice });
            setNotice(t('conversations.changes.redacted'));
          } catch (err) {
            setNotice(errorMessage(t, err));
            throw err;
          }
        }}
      />
      <SaveReplyDialog
        body={replyBody ?? ''}
        open={replyBody !== null}
        onOpenChange={(open) => (open ? undefined : setReplyBody(null))}
        onSaved={() => setNotice(t('conversations.thread.replySaved'))}
      />
      {notice ? (
        <p role="status" className="sr-only">
          {notice}
        </p>
      ) : null}
      {c.channel?.typing ? <VisitorPresence c={c} /> : null}
      <ReplyingComposer
        c={c}
        lastSeenSeq={lastContactSeq(thread.messages)}
        emailDefaults={c.channel?.email ? emailDefaults(thread.messages) : null}
        hint={hint}
        openReplies={openReplies}
        compose={compose}
        send={async (m) => {
          const sent = await send.mutateAsync(m);
          // Spec 0066: say what omni hid before it went out.
          if (sent.redactions?.length) setNotice(t('privacy.sentNotice', { kinds: kindsText(sent.redactions) }));
          return sent;
        }}
        replyTo={
          quoting && quoting.conversation === id
            ? { draft: quoting.draft, name: senderName(t, quoting.draft, people, me) }
            : null
        }
        onCancelReply={() => setQuoting(null)}
      />
    </>
  );
}

/** For an admin of the inbox, the way to the kinds of file it accepts (spec 0029 §9). */
function FileKindsLink({ inboxId }: { inboxId: string }) {
  const { t } = useTranslation();
  const inbox = useInbox(inboxId).data;
  if (inbox?.myAccess !== 'admin') return null;
  return (
    <Link
      to="/settings/inboxes/$inboxId"
      params={{ inboxId }}
      className="text-xs font-medium underline underline-offset-2"
    >
      {t('attachments.files.changeKinds')}
    </Link>
  );
}

function ConversationContact({ id, onResolved }: { id: string; onResolved: () => void }) {
  const conv = useConversation(id).data;
  return conv ? <ContactPanel conversation={conv} onResolved={onResolved} /> : null;
}

/** The heading of the list: the inbox, or the team view the address asks for (spec 0019). */
function useListTitle(scope: TeamScope | null): string {
  const { t } = useTranslation();
  const teams = useTeams().data;
  if (scope === null) return t('conversations.inbox.title');
  if (scope === 'mine') return t('conversations.teams.mine');
  if (scope === 'none') return t('conversations.teams.none');
  return teams?.find((team) => team.id === scope.teamId)?.name ?? t('conversations.teams.one');
}

/** The inbox: filters and list on the left, the open conversation on the right (spec 0015). */
export function InboxPage() {
  const { t } = useTranslation();
  // A custom role that sees only part of the inbox says so above the list (spec 0056 §9).
  const roleScope = useActiveTenant().data?.customRole?.scope;
  useDocumentTitle('conversations.inbox.title');
  const params = useParams({ strict: false }) as { conversationId?: string };
  const id = params.conversationId ?? null;
  const search = useSearch({ strict: false }) as InboxSearch;
  const scope = useMemo(() => parseTeamScope(search.team), [search.team]);
  const team = teamScopeParam(scope);
  // What the list keeps in the address: the team view, the filter and its view (spec 0038).
  const listSearch = useMemo<InboxSearch>(
    () => ({ team, filter: search.filter, view: search.view }),
    [team, search.filter, search.view],
  );
  const title = useListTitle(scope);
  const [filter, setFilter] = useState<ConversationFilter>('open');
  const live = useRealtime();
  const navigate = useNavigate();
  const [palette, setPalette] = useState(false);
  const [help, setHelp] = useState(false);
  // Below lg the contact panel opens as a sheet (spec 0070); another conversation closes it.
  const narrow = useBelowLg();
  const [contactOpen, setContactOpen] = useState<string | null>(null);
  // The palette's "Insert reply…" bumps this; the composer opens its `/` menu.
  const [openReplies, setOpenReplies] = useState(0);
  // Alt + R and Alt + N ask the composer for a tab (spec 0057).
  const [compose, setCompose] = useState<ComposeRequest | undefined>(undefined);
  // Same query as the list, so it costs nothing: j/k move through what the list shows.
  const loaded = useConversationList(filter, scope, search.filter).data?.pages.flatMap((p) => p.items);
  const conversations = useMemo(() => loaded ?? [], [loaded]);
  const ids = useMemo(() => conversations.map((c) => c.id), [conversations]);
  // The ids as they were before an action refetched the list: the next one is found among them.
  const idsRef = useRef(ids);
  idsRef.current = ids;
  const [selection, setSelection] = useState<Selection>(EMPTY_SELECTION);
  const [command, setCommand] = useState<BulkCommand | null>(null);
  // A filter or a refetch that hides rows takes them out of the selection (spec 0026 §9).
  useEffect(() => setSelection((s) => keepVisible(s, ids)), [ids]);
  const onToggle = useCallback(
    (cid: string, range: boolean) =>
      setSelection((s) => (range ? selectRange(s, idsRef.current, cid) : toggle(s, cid))),
    [],
  );
  const bulk = useCallback((action: BulkAction) => setCommand((c) => ({ action, seq: (c?.seq ?? 0) + 1 })), []);
  /** The open conversation left the list: open the next one, if this device wants it (spec 0026 §4). */
  const openNext = useCallback(
    (current: string, gone: ReadonlySet<string> = new Set()) => {
      if (!isNextOnResolve()) return;
      const next = nextOpen(idsRef.current, current, gone);
      if (next) void navigate({ to: '/c/$conversationId', params: { conversationId: next }, search: listSearch });
      else void navigate({ to: '/', search: listSearch });
    },
    [navigate, listSearch],
  );
  const resolvedOpen = useCallback(() => {
    if (id) openNext(id);
  }, [id, openNext]);
  const act = useConversationKeys(id, resolvedOpen);
  // The effect below keeps one listener; it reads the newest steps from here.
  const actRef = useRef(act);
  actRef.current = act;
  const bulkChanged = useCallback(
    (type: BulkActionType, changed: string[]) => {
      if (id && changed.includes(id) && leavesList(type, filter)) openNext(id, new Set(changed));
    },
    [id, filter, openNext],
  );
  const move = useCallback(
    (direction: 1 | -1) => {
      const next = neighbor(ids, id, direction);
      if (next && next !== id) {
        void navigate({ to: '/c/$conversationId', params: { conversationId: next }, search: listSearch });
      }
    },
    [ids, id, navigate, listSearch],
  );
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = e.target instanceof HTMLElement ? e.target : null;
      const typing = !!el && (el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName));
      const action = shortcutFor({
        key: e.key,
        code: e.code,
        ctrlKey: e.ctrlKey,
        metaKey: e.metaKey,
        altKey: e.altKey,
        shiftKey: e.shiftKey,
        typing,
      });
      if (!action || e.isComposing) return;
      const once = action === 'next' || action === 'previous' || !e.repeat;
      if (!once) return;
      // A dialog or a menu keeps its keys; the Alt keys wait until it is closed.
      const covered = Boolean(document.querySelector('[role="dialog"], [role="alertdialog"], [role="menu"]'));
      if (action === 'reply' || action === 'note') {
        if (!id || covered) return;
        e.preventDefault();
        setCompose((c) => ({ kind: action === 'note' ? 'note' : 'message', seq: (c?.seq ?? 0) + 1 }));
        return;
      }
      if (action === 'resolve' || action === 'reopen' || action === 'assignMe') {
        if (covered) return;
        if (actRef.current(action)) e.preventDefault();
        return;
      }
      if (action === 'markOpen') {
        if (!id || covered) return;
        e.preventDefault();
        onToggle(id, false);
        return;
      }
      if (action === 'clear') {
        // Esc belongs to an open dialog or menu first; with nothing marked it does nothing here.
        if (covered) return;
        setSelection((s) => (s.ids.length === 0 ? s : EMPTY_SELECTION));
        return;
      }
      e.preventDefault();
      if (action === 'select') {
        // The row with the keyboard focus, else the open conversation.
        const row = el?.closest<HTMLElement>('[data-conversation-id]')?.dataset.conversationId ?? id;
        if (row) onToggle(row, false);
      } else if (action === 'palette') setPalette(true);
      else if (action === 'help') setHelp(true);
      else move(action === 'next' ? 1 : -1);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [move, id, onToggle]);
  return (
    <>
      {/* The inbox takes the height of the window below the shell's header (h-12 in app-shell.tsx),
          so the list, the thread and the contact panel each scroll on their own and the composer
          stays at the bottom, instead of the whole page growing with the thread. */}
      {/* Ctrl K opens the inbox's own commands here (spec 0087 leaves it to them). */}
      <div className="flex min-h-0 flex-1 flex-col" data-command-palette="">
        <AppColumns
          open={id !== null}
          panel={id && !narrow ? <ConversationContact id={id} onResolved={resolvedOpen} /> : undefined}
          list={
            <>
              <h1 className="border-b p-4 text-base font-semibold">{title}</h1>
              {roleScope && roleScope !== 'all' ? (
                <p className="border-b px-4 py-1 text-xs text-muted-foreground">{t(`roles.scopeNote.${roleScope}`)}</p>
              ) : null}
              <FilterBar value={filter} onChange={setFilter} scoped={scope !== null} />
              <AdvancedFilter search={listSearch} conversationId={id} />
              {live === 'reconnecting' ? (
                <p role="status" className="border-b bg-muted px-3 py-1 text-xs text-muted-foreground">
                  {t('conversations.inbox.reconnecting')}
                </p>
              ) : null}
              <BulkBar
                selection={selection}
                onSelection={setSelection}
                conversations={conversations}
                filter={filter}
                command={command}
                onChanged={bulkChanged}
              />
              <ConversationList
                filter={filter}
                team={scope}
                search={listSearch}
                advanced={search.filter}
                activeId={id}
                selected={selection.ids}
                onToggle={onToggle}
              />
            </>
          }
        >
          {id ? (
            <OpenConversation
              key={id}
              id={id}
              search={listSearch}
              openReplies={openReplies}
              compose={compose}
              onResolved={resolvedOpen}
              onContact={narrow ? () => setContactOpen(id) : undefined}
            />
          ) : (
            <Empty>
              <EmptyHeader>
                <EmptyMedia variant="icon">
                  <MessageSquareIcon aria-hidden="true" />
                </EmptyMedia>
                <EmptyTitle>{t('conversations.inbox.pick')}</EmptyTitle>
                <EmptyDescription>{t('conversations.inbox.pickDescription')}</EmptyDescription>
              </EmptyHeader>
              <FirstStepsHint />
            </Empty>
          )}
        </AppColumns>
      </div>
      <InboxCommands
        open={palette}
        onOpenChange={setPalette}
        conversationId={id}
        onFilter={setFilter}
        onTeam={(value) => void navigate({ to: '/', search: { team: value } })}
        onMove={move}
        onHelp={() => setHelp(true)}
        onInsertReply={() => setOpenReplies((n) => n + 1)}
        selected={selection.ids.length}
        onBulk={bulk}
        onClearSelection={() => setSelection(EMPTY_SELECTION)}
        onResolved={resolvedOpen}
      />
      <ShortcutsHelp open={help} onOpenChange={setHelp} />
      {narrow && id ? (
        <Sheet open={contactOpen === id} onOpenChange={(open) => setContactOpen(open ? id : null)}>
          <SheetContent
            side="right"
            closeLabel={t('conversations.thread.closeContact')}
            className="w-full gap-0 overflow-y-auto p-0 sm:max-w-sm"
          >
            <SheetHeader className="sr-only">
              <SheetTitle>{t('conversations.thread.contactTitle')}</SheetTitle>
              <SheetDescription>{t('conversations.thread.contactDescription')}</SheetDescription>
            </SheetHeader>
            <ConversationContact
              id={id}
              onResolved={() => {
                setContactOpen(null);
                resolvedOpen();
              }}
            />
          </SheetContent>
        </Sheet>
      ) : null}
      <ResolvePromptHost onResolved={(done) => (done === id ? resolvedOpen() : undefined)} />
    </>
  );
}

/** An admin of a company with no channel yet is pointed to the first steps (spec 0071). */
function FirstStepsHint() {
  const { t } = useTranslation();
  const admin = useActiveTenant().data?.role === 'admin';
  const inboxes = useInboxes(false, admin).data;
  if (!admin || !inboxes || inboxes.length > 0) return null;
  return (
    <Link to="/settings/start" className="text-sm font-medium text-primary underline-offset-4 hover:underline">
      {t('onboarding.inboxHint')}
    </Link>
  );
}
