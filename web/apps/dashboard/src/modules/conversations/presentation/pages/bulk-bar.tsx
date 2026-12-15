import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@omni/ui/components/alert-dialog';
import { Button } from '@omni/ui/components/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@omni/ui/components/dropdown-menu';
import { FormError } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { CheckIcon, ChevronDownIcon, ChevronLeftIcon, ChevronRightIcon, RotateCcwIcon, XIcon } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useCurrentUser } from '@/modules/identity';
import { type Macro, useMacros } from '@/modules/replies';
import { useTeams } from '@/modules/teams';

import {
  afterResult,
  type BulkAction,
  type BulkActionType,
  type BulkItem,
  type BulkRequest,
  type BulkResult,
  MAX_BULK,
  parseTags,
  type Selection,
  selectLoaded,
} from '../../domain/bulk';
import { type Conversation, type ConversationFilter, PRIORITIES } from '../../domain/conversation';
import { BulkKeyReusedError, MacroChangedError, TooManyConversationsError } from '../../domain/errors';
import { useCommonInboxMembers } from '../hooks/common-members';
import { useBulk } from '../hooks/mutations';
import { errorMessage } from '../view-models/messages';
import { ContactName } from './conversation-list';

/** A request for the bar from elsewhere, such as the command palette; a new `seq` asks again. */
export interface BulkCommand {
  action: BulkAction;
  seq: number;
}

const MACRO_REASONS = [
  'variable_missing',
  'reply_window_closed',
  'contact_blocked',
  'conversation_resolved',
  'not_assignee',
  'not_assignable',
  'unknown_team',
  'too_many_tags',
  'forbidden',
  'macro_changed',
] as const;

const sendsMessages = (m: Macro | undefined) => m?.actions.some((a) => a.type === 'send_message') ?? false;

/**
 * The bar above the list while something is selected (spec 0026 §9): the count, the actions, the
 * confirmation and the result of each conversation. The list column is narrow at every width, so
 * the actions beyond resolving live in one «Acciones» menu.
 */
export function BulkBar({
  selection,
  onSelection,
  conversations,
  filter,
  command,
  onChanged,
}: {
  selection: Selection;
  onSelection: (s: Selection) => void;
  /** What the list shows, in its order. */
  conversations: readonly Conversation[];
  filter: ConversationFilter;
  command: BulkCommand | null;
  /** The ids the action changed, so the inbox can move on if the open one left the list. */
  onChanged: (type: BulkActionType, changed: string[]) => void;
}) {
  const { t } = useTranslation();
  const bulk = useBulk();
  const me = useCurrentUser().data;
  const teams = useTeams().data ?? [];
  const macros = useMacros();
  const count = selection.ids.length;
  const byId = new Map(conversations.map((c) => [c.id, c]));
  const inboxIds = [...new Set(selection.ids.flatMap((id) => byId.get(id)?.inboxId ?? []))].sort();
  const common = useCommonInboxMembers(inboxIds);
  const [pending, setPending] = useState<BulkAction | null>(null);
  const [tagsFor, setTagsFor] = useState<'add_tags' | 'remove_tags' | null>(null);
  // The actions menu shows one list at a time, so the inbox loads no submenus (ADR-0023).
  const [view, setView] = useState<'root' | 'assign' | 'team' | 'priority' | 'macro'>('root');
  const open = (e: Event, next: typeof view) => {
    e.preventDefault();
    setView(next);
  };
  const [result, setResult] = useState<{ request: BulkRequest; result: BulkResult } | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [showFailed, setShowFailed] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const applying = bulk.isPending;

  const macroOf = (a: BulkAction) =>
    a.type === 'apply_macro' ? macros.data?.find((m) => m.id === a.macroId) : undefined;

  const send = (request: BulkRequest) => {
    setError(null);
    setNotice(null);
    bulk.mutate(request, {
      onSuccess: (res) => {
        setResult({ request, result: res });
        setShowFailed(false);
        onSelection(afterResult(res.items));
        onChanged(
          request.action.type,
          res.items.filter((i) => i.outcome === 'changed').map((i) => i.conversationId),
        );
      },
      onError: (err) => {
        setResult(null);
        setError(err);
        if (err instanceof MacroChangedError) void macros.refetch();
      },
    });
  };

  // A new key per confirmation: a retry of the same one repeats nothing on the server.
  const apply = (action: BulkAction) => send({ key: crypto.randomUUID(), conversationIds: [...selection.ids], action });

  /** With more than one conversation, or a macro that writes to customers, it asks first. */
  const ask = (action: BulkAction) => {
    if (count === 0 || applying) return;
    if (count > 1 || sendsMessages(macroOf(action))) setPending(action);
    else apply(action);
  };

  const askRef = useRef(ask);
  askRef.current = ask;
  const lastSeq = useRef<number | null>(null);
  useEffect(() => {
    if (!command || command.seq === lastSeq.current) return;
    lastSeq.current = command.seq;
    askRef.current(command.action);
  }, [command]);

  if (count === 0 && !result && !error) return null;

  const memberName = (userId: string) =>
    userId === me?.id ? (me?.displayName ?? '') : (common?.find((m) => m.userId === userId)?.displayName ?? '');

  const title = (a: BulkAction): string => {
    switch (a.type) {
      case 'resolve':
        return t('bulk.confirm.resolve', { count });
      case 'reopen':
        return t('bulk.confirm.reopen', { count });
      case 'assign':
        return a.userId === null
          ? t('bulk.confirm.unassign', { count })
          : t('bulk.confirm.assign', { count, name: memberName(a.userId) });
      case 'set_team': {
        const name = teams.find((x) => x.id === a.teamId)?.name;
        return name ? t('bulk.confirm.team', { count, name }) : t('bulk.confirm.teamNone', { count });
      }
      case 'add_tags':
        return t('bulk.confirm.addTags', { count, tags: a.tags.join(', ') });
      case 'remove_tags':
        return t('bulk.confirm.removeTags', { count, tags: a.tags.join(', ') });
      case 'set_priority':
        return t('bulk.confirm.priority', { count, name: t(`conversations.priority.${a.priority}`) });
      case 'apply_macro': {
        const m = macroOf(a);
        return sendsMessages(m)
          ? t('bulk.confirm.sends', { count })
          : t('bulk.confirm.macro', { count, name: m?.name ?? '' });
      }
    }
  };

  const pendingMacro = pending ? macroOf(pending) : undefined;
  const sends = sendsMessages(pendingMacro);
  const failed = result?.result.items.filter((i) => i.outcome === 'failed' || i.outcome === 'not_processed') ?? [];
  const summary = result?.result.summary;

  const reason = (i: BulkItem): string => {
    if (i.outcome === 'not_processed' || i.reason === null) return t('bulk.reasons.not_processed');
    const base = t(`bulk.reasons.${i.reason}`);
    const detail = MACRO_REASONS.find((r) => r === i.detail);
    return detail ? t('bulk.withDetail', { reason: base, detail: t(`bulk.macroReasons.${detail}`) }) : base;
  };

  const failure = (err: unknown): string => {
    if (err instanceof TooManyConversationsError) return t('bulk.errors.tooMany', { max: MAX_BULK });
    if (err instanceof MacroChangedError) return t('bulk.errors.macroChanged');
    if (err instanceof BulkKeyReusedError) return t('bulk.errors.keyReused');
    return errorMessage(t, err);
  };

  const main: BulkAction = filter === 'resolved' ? { type: 'reopen' } : { type: 'resolve' };
  const loaded = conversations.map((c) => c.id);

  return (
    <section aria-label={t('bulk.bar')} className="flex flex-col gap-2 border-b bg-muted/40 p-2 text-sm">
      {count > 0 ? (
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-medium tabular-nums">{t('bulk.selected', { count })}</span>
          <span className="flex-1" />
          {applying ? (
            <span role="status" className="text-xs text-muted-foreground">
              {t('bulk.applying')}
            </span>
          ) : null}
          <Button type="button" size="sm" disabled={applying} onClick={() => ask(main)}>
            {main.type === 'resolve' ? <CheckIcon aria-hidden="true" /> : <RotateCcwIcon aria-hidden="true" />}
            {t(`bulk.${main.type}`)}
          </Button>
          <DropdownMenu onOpenChange={() => setView('root')}>
            <DropdownMenuTrigger asChild>
              <Button type="button" size="sm" variant="outline" disabled={applying}>
                {t('bulk.actions')}
                <ChevronDownIcon aria-hidden="true" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="max-h-80 min-w-52 overflow-y-auto">
              {view === 'root' ? (
                <>
                  <DropdownMenuItem onSelect={() => ask({ type: 'resolve' })}>{t('bulk.resolve')}</DropdownMenuItem>
                  <DropdownMenuItem onSelect={() => ask({ type: 'reopen' })}>{t('bulk.reopen')}</DropdownMenuItem>
                  {(['assign', 'team', 'priority', 'macro'] as const).map((v) => (
                    <DropdownMenuItem key={v} onSelect={(e) => open(e, v)}>
                      {t(`bulk.${v}`)}
                      <ChevronRightIcon aria-hidden="true" className="ml-auto" />
                    </DropdownMenuItem>
                  ))}
                  <DropdownMenuItem onSelect={() => setTagsFor('add_tags')}>{t('bulk.addTags')}</DropdownMenuItem>
                  <DropdownMenuItem onSelect={() => setTagsFor('remove_tags')}>{t('bulk.removeTags')}</DropdownMenuItem>
                </>
              ) : (
                <>
                  <DropdownMenuItem onSelect={(e) => open(e, 'root')}>
                    <ChevronLeftIcon aria-hidden="true" />
                    {t('bulk.back')}
                  </DropdownMenuItem>
                  <DropdownMenuSeparator />
                  <DropdownMenuLabel>{t(`bulk.${view}`)}</DropdownMenuLabel>
                </>
              )}
              {view === 'assign' ? (
                <>
                  {me ? (
                    <DropdownMenuItem onSelect={() => ask({ type: 'assign', userId: me.id })}>
                      {t('bulk.assignMe')}
                    </DropdownMenuItem>
                  ) : null}
                  <DropdownMenuItem onSelect={() => ask({ type: 'assign', userId: null })}>
                    {t('bulk.assignNobody')}
                  </DropdownMenuItem>
                  <DropdownMenuSeparator />
                  <DropdownMenuLabel>{t('bulk.members')}</DropdownMenuLabel>
                  {common === null ? (
                    <DropdownMenuItem disabled>{t('bulk.loadingMembers')}</DropdownMenuItem>
                  ) : common.filter((m) => m.userId !== me?.id).length === 0 ? (
                    <DropdownMenuItem disabled>{t('bulk.noCommonMembers')}</DropdownMenuItem>
                  ) : (
                    common
                      .filter((m) => m.userId !== me?.id)
                      .map((m) => (
                        <DropdownMenuItem key={m.userId} onSelect={() => ask({ type: 'assign', userId: m.userId })}>
                          {m.displayName}
                        </DropdownMenuItem>
                      ))
                  )}
                </>
              ) : null}
              {view === 'team' ? (
                <>
                  {teams.map((team) => (
                    <DropdownMenuItem key={team.id} onSelect={() => ask({ type: 'set_team', teamId: team.id })}>
                      {team.name}
                    </DropdownMenuItem>
                  ))}
                  <DropdownMenuItem onSelect={() => ask({ type: 'set_team', teamId: null })}>
                    {t('bulk.teamNone')}
                  </DropdownMenuItem>
                </>
              ) : null}
              {view === 'priority'
                ? PRIORITIES.map((p) => (
                    <DropdownMenuItem key={p} onSelect={() => ask({ type: 'set_priority', priority: p })}>
                      {t(`conversations.priority.${p}`)}
                    </DropdownMenuItem>
                  ))
                : null}
              {view === 'macro' ? (
                (macros.data ?? []).length === 0 ? (
                  <DropdownMenuItem disabled>{t('bulk.noMacros')}</DropdownMenuItem>
                ) : (
                  (macros.data ?? []).map((m) => (
                    <DropdownMenuItem
                      key={m.id}
                      onSelect={() => ask({ type: 'apply_macro', macroId: m.id, macroVersion: m.version })}
                    >
                      {m.name}
                    </DropdownMenuItem>
                  ))
                )
              ) : null}
            </DropdownMenuContent>
          </DropdownMenu>
          <Button
            type="button"
            size="icon"
            variant="ghost"
            aria-label={t('bulk.clear')}
            disabled={applying}
            onClick={() => {
              onSelection({ ids: [], anchor: null });
              setNotice(null);
            }}
          >
            <XIcon aria-hidden="true" />
          </Button>
        </div>
      ) : null}
      {count > 0 ? (
        <div className="flex flex-wrap items-center gap-2 text-xs">
          <Button
            type="button"
            size="sm"
            variant="link"
            className="h-auto p-0 text-xs"
            disabled={applying}
            onClick={() => {
              const s = selectLoaded(loaded);
              onSelection(s);
              setNotice(t('bulk.loadedSelected', { count: s.ids.length }));
            }}
          >
            {t('bulk.selectLoaded')}
          </Button>
          <span role="status" className="text-muted-foreground">
            {notice}
            {loaded.length > MAX_BULK && notice ? ` ${t('bulk.max', { max: MAX_BULK })}` : null}
          </span>
        </div>
      ) : null}
      {result && summary ? (
        <div className="flex flex-col gap-1">
          <div className="flex flex-wrap items-center gap-2">
            <p role="status" className="min-w-0 flex-1">
              {[
                summary.changed ? t('bulk.result.changed', { count: summary.changed }) : null,
                summary.unchanged ? t('bulk.result.unchanged', { count: summary.unchanged }) : null,
                summary.failed ? t('bulk.result.failed', { count: summary.failed }) : null,
                summary.notProcessed ? t('bulk.result.notProcessed', { count: summary.notProcessed }) : null,
              ]
                .filter(Boolean)
                .join(' · ')}
            </p>
            {failed.length > 0 ? (
              <Button
                type="button"
                size="sm"
                variant="link"
                className="h-auto p-0"
                onClick={() => setShowFailed((v) => !v)}
              >
                {showFailed ? t('bulk.result.hide') : t('bulk.result.show')}
              </Button>
            ) : null}
            {summary.notProcessed > 0 ? (
              <Button
                type="button"
                size="sm"
                variant="outline"
                disabled={applying}
                onClick={() => send(result.request)}
              >
                {t('bulk.result.retry')}
              </Button>
            ) : null}
            <Button
              type="button"
              size="icon"
              variant="ghost"
              aria-label={t('bulk.result.close')}
              onClick={() => {
                setResult(null);
                setShowFailed(false);
              }}
            >
              <XIcon aria-hidden="true" />
            </Button>
          </div>
          {result.result.duplicate ? (
            <p className="text-xs text-muted-foreground">{t('bulk.result.duplicate')}</p>
          ) : null}
          {showFailed ? (
            <>
              <ul aria-label={t('bulk.result.list')} className="flex flex-col gap-1 text-xs">
                {failed.map((i) => {
                  const c = byId.get(i.conversationId);
                  return (
                    <li key={i.conversationId} className="flex flex-wrap gap-1">
                      {c ? (
                        <>
                          <span className="tabular-nums">#{c.number}</span>
                          <span className="font-medium">
                            <ContactName id={c.contactId} />
                          </span>
                        </>
                      ) : null}
                      <span className="text-muted-foreground">{reason(i)}</span>
                    </li>
                  );
                })}
              </ul>
              <p className="text-xs text-muted-foreground">{t('bulk.result.keptSelected')}</p>
            </>
          ) : null}
        </div>
      ) : null}
      {error ? <FormError message={failure(error)} /> : null}

      <AlertDialog open={pending !== null} onOpenChange={(open) => (open ? undefined : setPending(null))}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{pending ? title(pending) : ''}</AlertDialogTitle>
            <AlertDialogDescription>
              {sends && pendingMacro
                ? t('bulk.confirm.sendsDescription', { name: pendingMacro.name })
                : t('bulk.confirm.description')}
            </AlertDialogDescription>
          </AlertDialogHeader>
          {pendingMacro ? (
            <div className="text-sm">
              <p>{t('bulk.confirm.steps')}</p>
              <ul className="list-disc pl-5">
                {pendingMacro.actions.map((a, i) => (
                  // Steps have no id of their own; their place in the macro is stable while the dialog is open.
                  // biome-ignore lint/suspicious/noArrayIndexKey: the order is the identity of a step.
                  <li key={i}>{t(`replies.macros.types.${a.type}`)}</li>
                ))}
              </ul>
            </div>
          ) : null}
          <AlertDialogFooter>
            <AlertDialogCancel>{t('bulk.confirm.cancel')}</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => {
                if (pending) apply(pending);
                setPending(null);
              }}
            >
              {sends ? t('bulk.confirm.send') : t('bulk.confirm.apply')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <TagsDialog
        kind={tagsFor}
        onClose={() => setTagsFor(null)}
        onTags={(kind, tags) => {
          setTagsFor(null);
          ask({ type: kind, tags });
        }}
      />
    </section>
  );
}

function TagsDialog({
  kind,
  onClose,
  onTags,
}: {
  kind: 'add_tags' | 'remove_tags' | null;
  onClose: () => void;
  onTags: (kind: 'add_tags' | 'remove_tags', tags: string[]) => void;
}) {
  const { t } = useTranslation();
  const [text, setText] = useState('');
  const [invalid, setInvalid] = useState(false);
  return (
    <Dialog
      open={kind !== null}
      onOpenChange={(open) => {
        if (open) return;
        setText('');
        setInvalid(false);
        onClose();
      }}
    >
      <DialogContent closeLabel={t('bulk.tags.cancel')}>
        <DialogTitle>{kind === 'remove_tags' ? t('bulk.tags.removeTitle') : t('bulk.tags.addTitle')}</DialogTitle>
        <DialogDescription>{t('bulk.tags.hint')}</DialogDescription>
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            const tags = parseTags(text);
            if (!tags || !kind) {
              setInvalid(true);
              return;
            }
            setText('');
            setInvalid(false);
            onTags(kind, tags);
          }}
        >
          <Input
            autoFocus
            aria-label={t('bulk.tags.label')}
            aria-invalid={invalid || undefined}
            value={text}
            onChange={(e) => setText(e.target.value)}
          />
          {invalid ? <FormError message={t('bulk.tags.invalid')} /> : null}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={onClose}>
              {t('bulk.tags.cancel')}
            </Button>
            <Button type="submit">{t('bulk.tags.next')}</Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
