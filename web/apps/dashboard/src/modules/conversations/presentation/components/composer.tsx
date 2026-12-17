import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { Textarea } from '@omni/ui/components/textarea';
import { ClockIcon, FileTextIcon, MessageSquareTextIcon } from 'lucide-react';
import { type ReactNode, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  type ChannelFeatures,
  type MessageKind,
  type OutgoingMessage,
  type ReplyWindow,
  type TemplateToSend,
  windowAt,
} from '../../domain/conversation';
import { NewMessagesError } from '../../domain/errors';
import { cx as cn } from '../view-models/classes';
import { useDateText } from '../view-models/dates';
import { errorMessage } from '../view-models/messages';

/** Longest text the composer takes when the channel sets no limit (messages.body). */
const MAX_BODY = 20000;
/** setTimeout cannot wait longer than this. */
const MAX_TIMER = 2 ** 31 - 1;

/** The window's state now, moving from open to closed on its own when closesAt passes. */
function useWindowState(w: ReplyWindow | undefined): ReplyWindow['state'] {
  const [now, setNow] = useState(() => new Date());
  // biome-ignore lint/correctness/useExhaustiveDependencies: `now` re-arms the timer after a capped wait.
  useEffect(() => {
    if (w?.state !== 'open' || !w.closesAt) return;
    const wait = w.closesAt.getTime() - Date.now();
    if (wait <= 0) return;
    const id = setTimeout(() => setNow(new Date()), Math.min(wait + 50, MAX_TIMER));
    return () => clearTimeout(id);
  }, [w, now]);
  return windowAt(w, now);
}

/** The pill that says whether free text can go now (spec 0020). Nothing for a channel without a window. */
function WindowPill({ state, closesAt }: { state: ReplyWindow['state']; closesAt: Date | null }) {
  const { t } = useTranslation();
  const date = useDateText();
  if (state === 'none') return null;
  const open = state === 'open';
  return (
    <span
      role="status"
      className={cn(
        'inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-xs',
        open
          ? 'text-muted-foreground'
          : 'border-amber-300 bg-amber-50 text-amber-900 dark:border-amber-800 dark:bg-amber-950/40 dark:text-amber-100',
      )}
    >
      <ClockIcon className="size-3" aria-hidden="true" />
      {open && closesAt
        ? t('conversations.window.openUntil', { date: date(closesAt) })
        : t('conversations.window.closed')}
    </span>
  );
}

/**
 * Reply, internal note or approved template. The draft keeps one `clientMessageId` until it is
 * sent, so a retry after a timeout never duplicates the message (spec 0012). A 409 new_messages
 * keeps the text. On a channel with a reply window (spec 0020) a closed window leaves only notes and
 * templates.
 */
export interface TemplatePickerSlot {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Resolves when the message is stored; rejects with a domain error. */
  send: (t: TemplateToSend) => Promise<unknown>;
}

/** A key the composer offers the open replies menu; true when the menu used it. */
export type MenuKeyHandler = (key: string) => boolean;

/** What the composer passes to the canned replies menu it opens with `/` (spec 0024 §4). */
export interface ReplyMenuSlot {
  /** What was typed after `/`, in lowercase. */
  query: string;
  /** Puts the text in place of `/query`; `missing` names the variables left without a value. */
  onInsert: (text: string, missing: string[]) => void;
  onClose: () => void;
  bindKeys: (handler: MenuKeyHandler | null) => void;
}

/** What `/` opens: the start of the `/` and what follows it up to the caret. */
interface Slash {
  start: number;
  query: string;
}

function slashAt(text: string, caret: number): Slash | null {
  const start = text.lastIndexOf('\n', caret - 1) + 1;
  const m = /^\/([a-z0-9_-]*)$/i.exec(text.slice(start, caret));
  return m ? { start, query: (m[1] ?? '').toLowerCase() } : null;
}

export function Composer({
  lastSeenSeq,
  disabledHint,
  window,
  channel,
  templatePicker,
  replyMenu,
  unresolved,
  openReplies,
  send,
  onTyping,
}: {
  lastSeenSeq: number;
  disabledHint: string | null;
  window?: ReplyWindow;
  channel?: ChannelFeatures;
  /** Draws the template dialog; the page owns its data (components are props-only). */
  templatePicker?: (p: TemplatePickerSlot) => ReactNode;
  /** Draws the canned replies menu (spec 0024); without it, `/` is plain text. */
  replyMenu?: (p: ReplyMenuSlot) => ReactNode;
  /** The variables still written in a text, as people read them; sending such a text asks first. */
  unresolved?: (text: string) => string[];
  /** Changes when the palette asks to insert a reply: opens the menu. */
  openReplies?: number;
  send: (m: OutgoingMessage) => Promise<unknown>;
  /** Called as the person writes a reply, never a note: the contact may see them typing. */
  onTyping?: () => void;
}) {
  const { t } = useTranslation();
  const [kind, setKind] = useState<MessageKind>('message');
  const [body, setBody] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const [picker, setPicker] = useState(false);
  const draftId = useRef(crypto.randomUUID());
  const templateDraftId = useRef(crypto.randomUUID());
  const state = useWindowState(window);
  const area = useRef<HTMLTextAreaElement>(null);
  const menuKeys = useRef<MenuKeyHandler | null>(null);
  const [slash, setSlash] = useState<Slash | null>(null);
  const [inserted, setInserted] = useState<string[]>([]);
  const [confirming, setConfirming] = useState<string[]>([]);

  // The palette's "Insert reply…": a `/` on a new line and the menu open.
  const asked = useRef(openReplies);
  useEffect(() => {
    if (openReplies === asked.current) return;
    asked.current = openReplies;
    if (!disabledHint) startReply();
  });

  if (disabledHint) {
    return <p className="border-t p-4 text-sm text-muted-foreground">{disabledHint}</p>;
  }

  const templates = channel?.templates === true && templatePicker !== undefined;
  const closed = kind === 'message' && state === 'closed';
  const maxLength = kind === 'message' && channel?.maxTextLength ? channel.maxTextLength : MAX_BODY;

  const menuOpen = replyMenu !== undefined && slash !== null && !closed;

  const track = (text: string, caret: number) => setSlash(replyMenu ? slashAt(text, caret) : null);

  /** Opens the menu with a `/` at the start of a line, at the end of the text. */
  function startReply() {
    if (!replyMenu || closed) return;
    const next = body === '' || body.endsWith('\n') ? `${body}/` : `${body}\n/`;
    setBody(next);
    setSlash({ start: next.length - 1, query: '' });
    requestAnimationFrame(() => {
      area.current?.focus();
      area.current?.setSelectionRange(next.length, next.length);
    });
  }

  const insert = (text: string, missing: string[]) => {
    if (!slash) return;
    const caret = area.current?.selectionStart ?? body.length;
    const next = body.slice(0, slash.start) + text + body.slice(Math.max(caret, slash.start));
    const at = slash.start + text.length;
    setBody(next.slice(0, maxLength));
    setSlash(null);
    setInserted(missing);
    requestAnimationFrame(() => {
      area.current?.focus();
      area.current?.setSelectionRange(at, at);
    });
  };

  const submit = async (anyway = false) => {
    const text = body.trim();
    if (!text || busy || closed) return;
    const left = unresolved?.(text) ?? [];
    if (left.length > 0 && !anyway) {
      setConfirming(left);
      return;
    }
    setConfirming([]);
    setBusy(true);
    setError(null);
    try {
      await send({ kind, body: text, clientMessageId: draftId.current, lastSeenSeq });
      setBody('');
      setInserted([]);
      draftId.current = crypto.randomUUID();
    } catch (e) {
      setError(e);
      // The text stays; only a rejected-by-content error needs a new idempotency key.
      if (e instanceof NewMessagesError) draftId.current = crypto.randomUUID();
    } finally {
      setBusy(false);
    }
  };

  const sendTemplate = async (template: TemplateToSend) => {
    try {
      await send({ kind: 'template', body: '', template, clientMessageId: templateDraftId.current, lastSeenSeq });
      setError(null);
    } finally {
      // Each template sent, or tried again with other values, is a message of its own.
      templateDraftId.current = crypto.randomUUID();
    }
  };

  return (
    <>
      <form
        className="flex flex-col gap-2 border-t p-3"
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <fieldset aria-label={t('conversations.composer.label')} className="m-0 min-w-0 flex gap-1">
            {(['message', 'note'] as const).map((k) => (
              <Button
                key={k}
                type="button"
                size="sm"
                variant={k === kind ? 'secondary' : 'ghost'}
                aria-pressed={k === kind}
                onClick={() => setKind(k)}
              >
                {k === 'message' ? t('conversations.composer.reply') : t('conversations.composer.noteTab')}
              </Button>
            ))}
          </fieldset>
          {kind === 'message' ? <WindowPill state={state} closesAt={window?.closesAt ?? null} /> : null}
        </div>
        {closed ? (
          <div className="flex flex-col items-start gap-2 rounded-md border border-dashed p-3 text-sm">
            <p className="text-muted-foreground">
              {templates ? t('conversations.window.closedHelp') : t('conversations.window.closedNoTemplates')}
            </p>
            {templates ? (
              <Button type="button" size="sm" onClick={() => setPicker(true)}>
                <FileTextIcon aria-hidden="true" />
                {t('conversations.templates.pick')}
              </Button>
            ) : null}
          </div>
        ) : (
          <div className="relative">
            {menuOpen
              ? replyMenu({
                  query: slash.query,
                  onInsert: insert,
                  onClose: () => setSlash(null),
                  bindKeys: (h) => {
                    menuKeys.current = h;
                  },
                })
              : null}
            <Textarea
              ref={area}
              aria-label={t('conversations.composer.label')}
              aria-autocomplete={replyMenu ? 'list' : undefined}
              aria-expanded={replyMenu ? menuOpen : undefined}
              value={body}
              maxLength={maxLength}
              rows={3}
              placeholder={
                kind === 'note' ? t('conversations.composer.notePlaceholder') : t('conversations.composer.placeholder')
              }
              onChange={(e) => {
                setBody(e.target.value);
                setConfirming([]);
                if (kind === 'message') onTyping?.();
                track(e.target.value, e.target.selectionStart);
              }}
              onSelect={(e) => track(e.currentTarget.value, e.currentTarget.selectionStart)}
              onBlur={() => setSlash(null)}
              onKeyDown={(e) => {
                const modified = e.ctrlKey || e.metaKey || e.altKey || e.shiftKey;
                if (menuOpen && !modified && menuKeys.current?.(e.key)) {
                  e.preventDefault();
                  return;
                }
                if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
                  e.preventDefault();
                  void submit();
                }
              }}
            />
          </div>
        )}
        {inserted.length > 0 && confirming.length === 0 ? (
          <p role="status" className="text-xs text-amber-700 dark:text-amber-300">
            {t('replies.missing.inserted', { names: inserted.join(', ') })}
          </p>
        ) : null}
        {confirming.length > 0 ? (
          <div
            role="alert"
            className="flex flex-col gap-2 rounded-md border border-amber-300 p-3 text-sm dark:border-amber-800"
          >
            <p>{t('replies.missing.confirm', { names: confirming.join(', ') })}</p>
            <div className="flex gap-2">
              <Button type="button" size="sm" onClick={() => void submit(true)}>
                {t('replies.missing.sendAnyway')}
              </Button>
              <Button type="button" size="sm" variant="ghost" onClick={() => setConfirming([])}>
                {t('replies.missing.keepEditing')}
              </Button>
            </div>
          </div>
        ) : null}
        {error ? <FormError message={errorMessage(t, error)} /> : null}
        {closed ? null : (
          <div className="flex items-center justify-end gap-2">
            {replyMenu ? (
              <Button type="button" variant="ghost" onClick={startReply}>
                <MessageSquareTextIcon aria-hidden="true" />
                {t('replies.menu.open')}
              </Button>
            ) : null}
            {templates && kind === 'message' ? (
              <Button type="button" variant="ghost" onClick={() => setPicker(true)}>
                <FileTextIcon aria-hidden="true" />
                {t('conversations.templates.open')}
              </Button>
            ) : null}
            <Button type="submit" disabled={busy || body.trim() === ''}>
              {busy ? t('conversations.composer.sending') : t('conversations.composer.send')}
            </Button>
          </div>
        )}
      </form>
      {/* Outside the form: React events of the dialog's own form would bubble into this one. */}
      {templates ? templatePicker?.({ open: picker, onOpenChange: setPicker, send: sendTemplate }) : null}
    </>
  );
}
