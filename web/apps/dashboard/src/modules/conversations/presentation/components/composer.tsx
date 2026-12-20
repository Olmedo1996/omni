import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { Textarea } from '@omni/ui/components/textarea';
import { ClockIcon, FileTextIcon, MessageSquareTextIcon, PaperclipIcon } from 'lucide-react';
import { lazy, type ReactNode, Suspense, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  type ChannelFeatures,
  type EmailDefaults,
  type EmailReplyOptions,
  type MessageKind,
  type OutgoingMessage,
  type ReplyWindow,
  type TemplateToSend,
  type UploadedFile,
  windowAt,
} from '../../domain/conversation';
import { AttachmentNotSupportedError, NewMessagesError } from '../../domain/errors';
import { filterMentionables, type Mentionable, type MentionQuery, mentionAt, mentionIds } from '../../domain/mentions';
import { cx as cn } from '../view-models/classes';
import { useDateText } from '../view-models/dates';
import { addDrafts, canSend, type DraftFile, draftIds, markUnsupported, settleDraft } from '../view-models/drafts';
import { useBytesText } from '../view-models/files';
import { errorMessage } from '../view-models/messages';
import { ComposerFiles } from './composer-files';
import { MentionMenu } from './mention-menu';

// CC, BCC and subject load only in an email inbox (spec 0035).
const EmailReplyFields = lazy(() => import('./email-reply-fields').then((m) => ({ default: m.EmailReplyFields })));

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

/** How the composer uploads files (spec 0029); absent when the storage is off. */
export interface ComposerFilesSlot {
  /** Size limit of one file, in bytes. */
  maxBytes: number;
  upload: (file: File) => Promise<UploadedFile>;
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
  files: filesSlot,
  mentionables,
  emailDefaults,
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
  files?: ComposerFilesSlot;
  /** Who a note can mention (spec 0030): `@` opens the list. Without it, `@` is plain text. */
  mentionables?: readonly Mentionable[];
  /** In an email inbox (channel.email): To, subject and CC of the contact's last mail (spec 0035). */
  emailDefaults?: EmailDefaults | null;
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
  const [files, setFiles] = useState<DraftFile[]>([]);
  const filesNow = useRef<DraftFile[]>([]);
  filesNow.current = files;
  const [notice, setNotice] = useState<string | null>(null);
  const [dragging, setDragging] = useState(false);
  const filePicker = useRef<HTMLInputElement>(null);
  const bytes = useBytesText();
  const [mention, setMention] = useState<MentionQuery | null>(null);
  const [mentionActive, setMentionActive] = useState(0);
  const [picked, setPicked] = useState<Mentionable[]>([]);
  const mentionListId = useId();
  const [mail, setMail] = useState<EmailReplyOptions | null>(null);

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
  const mailing = channel?.email === true && kind === 'message';

  const mentionOpen = kind === 'note' && mentionables !== undefined && mention !== null;
  const mentionMatches = mentionOpen ? filterMentionables(mentionables, mention.query) : [];

  const track = (text: string, caret: number) => {
    setSlash(replyMenu ? slashAt(text, caret) : null);
    const next = kind === 'note' && mentionables ? mentionAt(text, caret) : null;
    setMention((cur) => (cur?.start === next?.start && cur?.query === next?.query ? cur : next));
    if (next?.query !== mention?.query) setMentionActive(0);
  };

  /** Puts `@Name ` in place of `@query` and remembers who it is. */
  const pickMention = (p: Mentionable) => {
    if (!mention) return;
    const caret = area.current?.selectionStart ?? body.length;
    const text = `@${p.displayName} `;
    const next = (body.slice(0, mention.start) + text + body.slice(Math.max(caret, mention.start))).slice(0, maxLength);
    const at = mention.start + text.length;
    setBody(next);
    setMention(null);
    setPicked((cur) => (cur.some((x) => x.userId === p.userId) ? cur : [...cur, p]));
    requestAnimationFrame(() => {
      area.current?.focus();
      area.current?.setSelectionRange(at, at);
    });
  };

  /** Arrow keys, Enter, Tab and Escape while the `@` list is open; true when it used the key. */
  const mentionKey = (key: string): boolean => {
    if (!mentionOpen) return false;
    if (key === 'Escape') {
      setMention(null);
      return true;
    }
    if (mentionMatches.length === 0) return false;
    if (key === 'ArrowDown' || key === 'ArrowUp') {
      const step = key === 'ArrowDown' ? 1 : -1;
      setMentionActive((i) => (i + step + mentionMatches.length) % mentionMatches.length);
      return true;
    }
    if (key === 'Enter' || key === 'Tab') {
      const p = mentionMatches[Math.min(mentionActive, mentionMatches.length - 1)];
      if (p) pickMention(p);
      return true;
    }
    return false;
  };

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

  /** Adds picked, dropped or pasted files and starts uploading each one. */
  const addFiles = (list: readonly File[]) => {
    if (!filesSlot || list.length === 0) return;
    const byKey = new Map<string, File>(list.map((file) => [crypto.randomUUID(), file]));
    const picked = [...byKey].map(([key, file]) => ({ key, name: file.name || 'archivo', size: file.size }));
    const r = addDrafts(filesNow.current, picked, filesSlot.maxBytes);
    filesNow.current = r.files;
    setFiles(r.files);
    setNotice(
      [
        r.tooLarge.length > 0
          ? t('attachments.files.tooLarge', { names: r.tooLarge.join(', '), max: bytes(filesSlot.maxBytes) })
          : '',
        r.overCount > 0 ? t('attachments.files.tooMany', { count: r.overCount }) : '',
      ]
        .filter(Boolean)
        .join(' ') || null,
    );
    setError(null);
    for (const p of r.started) {
      const file = byKey.get(p.key);
      if (!file) continue;
      filesSlot.upload(file).then(
        (u) => setFiles((cur) => settleDraft(cur, p.key, u)),
        (e: unknown) => setFiles((cur) => settleDraft(cur, p.key, { error: e })),
      );
    }
  };

  const removeFile = (key: string) => {
    setFiles((cur) => cur.filter((f) => f.key !== key));
    setNotice(null);
  };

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
    if (!canSend(text, files) || busy || closed) return;
    const left = text ? (unresolved?.(text) ?? []) : [];
    if (left.length > 0 && !anyway) {
      setConfirming(left);
      return;
    }
    setConfirming([]);
    setBusy(true);
    setError(null);
    try {
      const attachmentIds = draftIds(files);
      const mentioned = kind === 'note' ? mentionIds(text, picked) : [];
      await send({
        kind,
        body: text,
        ...(attachmentIds.length > 0 ? { attachmentIds } : {}),
        ...(mentioned.length > 0 ? { mentionIds: mentioned } : {}),
        ...(mailing && mail ? { email: mail } : {}),
        clientMessageId: draftId.current,
        lastSeenSeq,
      });
      setBody('');
      setMail(null);
      setFiles([]);
      setNotice(null);
      setInserted([]);
      setPicked([]);
      draftId.current = crypto.randomUUID();
    } catch (e) {
      setError(e);
      if (e instanceof AttachmentNotSupportedError) setFiles((cur) => markUnsupported(cur, e.attachmentId));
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
        className={cn('flex flex-col gap-2 border-t p-3', dragging && 'bg-muted/60 ring-2 ring-primary ring-inset')}
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
        onDragOver={(e) => {
          if (!filesSlot || closed || !e.dataTransfer.types.includes('Files')) return;
          e.preventDefault();
          setDragging(true);
        }}
        onDragLeave={(e) => {
          if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setDragging(false);
        }}
        onDrop={(e) => {
          if (!filesSlot || closed) return;
          e.preventDefault();
          setDragging(false);
          addFiles([...e.dataTransfer.files]);
        }}
      >
        {dragging ? <p className="sr-only">{t('conversations.composer.dropHere')}</p> : null}
        <div className="flex flex-wrap items-center justify-between gap-2">
          <fieldset aria-label={t('conversations.composer.label')} className="m-0 min-w-0 flex gap-1">
            {(['message', 'note'] as const).map((k) => (
              <Button
                key={k}
                type="button"
                size="sm"
                variant={k === kind ? 'secondary' : 'ghost'}
                aria-pressed={k === kind}
                onClick={() => {
                  setKind(k);
                  setMention(null);
                }}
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
          <div className="relative flex flex-col gap-2">
            {mailing ? (
              <Suspense fallback={null}>
                <EmailReplyFields defaults={emailDefaults ?? null} value={mail} onChange={setMail} disabled={busy} />
              </Suspense>
            ) : null}
            <ComposerFiles files={files} onRemove={removeFile} />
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
            {mentionOpen ? (
              <MentionMenu
                id={mentionListId}
                people={mentionMatches}
                active={mentionActive}
                onPick={pickMention}
                onHover={setMentionActive}
              />
            ) : null}
            <Textarea
              ref={area}
              aria-label={t('conversations.composer.label')}
              aria-autocomplete={replyMenu || mentionables ? 'list' : undefined}
              aria-expanded={replyMenu || mentionables ? menuOpen || mentionOpen : undefined}
              aria-controls={mentionOpen && mentionMatches.length > 0 ? mentionListId : undefined}
              aria-activedescendant={
                mentionOpen && mentionMatches.length > 0 ? `${mentionListId}-${mentionActive}` : undefined
              }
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
              onPaste={(e) => {
                // A pasted screenshot becomes a file; text copied with a picture of itself stays text.
                const pasted = [...e.clipboardData.files];
                if (!filesSlot || pasted.length === 0 || e.clipboardData.getData('text/plain') !== '') return;
                e.preventDefault();
                addFiles(pasted);
              }}
              onBlur={() => {
                setSlash(null);
                setMention(null);
              }}
              onKeyDown={(e) => {
                const modified = e.ctrlKey || e.metaKey || e.altKey || e.shiftKey;
                if (menuOpen && !modified && menuKeys.current?.(e.key)) {
                  e.preventDefault();
                  return;
                }
                if (!modified && mentionKey(e.key)) {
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
        {notice ? (
          <p role="status" className="text-xs text-amber-700 dark:text-amber-300">
            {notice}
          </p>
        ) : null}
        {error ? <FormError message={errorMessage(t, error)} /> : null}
        {closed ? null : (
          <div className="flex items-center justify-end gap-2">
            {filesSlot ? (
              <>
                <input
                  ref={filePicker}
                  type="file"
                  multiple
                  hidden
                  tabIndex={-1}
                  onChange={(e) => {
                    addFiles([...(e.target.files ?? [])]);
                    e.target.value = '';
                  }}
                />
                <Button
                  type="button"
                  variant="ghost"
                  className="mr-auto"
                  aria-label={t('conversations.composer.attach')}
                  title={t('conversations.composer.attach')}
                  onClick={() => filePicker.current?.click()}
                >
                  <PaperclipIcon aria-hidden="true" />
                </Button>
              </>
            ) : null}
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
            <Button type="submit" disabled={busy || !canSend(body, files)}>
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
