import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { Textarea } from '@omni/ui/components/textarea';
import {
  BoldIcon,
  CalendarClockIcon,
  ClockIcon,
  CodeIcon,
  FileTextIcon,
  ItalicIcon,
  LinkIcon,
  ListChecksIcon,
  ListIcon,
  ListOrderedIcon,
  MessageSquareTextIcon,
  MicIcon,
  PaperclipIcon,
  ReplyIcon,
  SignatureIcon,
  SmileIcon,
  StrikethroughIcon,
  TypeIcon,
  XIcon,
} from 'lucide-react';
import { lazy, type ReactNode, Suspense, useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { quickTime } from '@/shared/time/quick-times';
import {
  type ChannelFeatures,
  canQuote,
  type EmailDefaults,
  type EmailReplyOptions,
  type MessageKind,
  type OutgoingMessage,
  type ReplyDraft,
  type ReplyWindow,
  type TemplateToSend,
  type UploadedFile,
  windowAt,
  windowDeadline,
} from '../../domain/conversation';
import { AttachmentNotSupportedError, NewMessagesError, ScheduleError } from '../../domain/errors';
import { type Edit, insertLink, type Mark, shortcutMark, toggleList, toggleMark } from '../../domain/format';
import { filterMentionables, type Mentionable, type MentionQuery, mentionAt, mentionIds } from '../../domain/mentions';
import { cleanOptions, type OptionDraft, type OptionsToSend, optionsReady } from '../../domain/options';
import type { ScheduleToSend } from '../../domain/scheduled';
import { type ComposerSignature, signatureLength, signsByDefault, withSignature } from '../../domain/signature';
import { cx as cn } from '../view-models/classes';
import { useDateText } from '../view-models/dates';
import { readDraft, writeDraft } from '../view-models/draft-store';
import { addDrafts, canSend, type DraftFile, draftIds, markUnsupported, settleDraft } from '../view-models/drafts';
import { useBytesText } from '../view-models/files';
import { errorMessage } from '../view-models/messages';
import { canRecordVoice, useVoiceRecorder } from '../view-models/voice';
import { ComposerFiles } from './composer-files';
import { MentionMenu } from './mention-menu';
import { OptionsEditor } from './options-editor';
import { VoiceBar } from './voice-bar';

// CC, BCC and subject load only in an email inbox (spec 0035).
const EmojiPicker = lazy(() => import('./emoji-picker').then((m) => ({ default: m.EmojiPicker })));
const ScheduleDialog = lazy(() => import('./schedule-dialog').then((m) => ({ default: m.ScheduleDialog })));
const EmailReplyFields = lazy(() => import('./email-reply-fields').then((m) => ({ default: m.EmailReplyFields })));

/** Longest text the composer takes when the channel sets no limit (messages.body). */
const MAX_BODY = 20000;
/** The keys of the link shortcut, shown in its button's tooltip. */
const LINK_KEYS = 'Ctrl+K';
/** setTimeout cannot wait longer than this. */
const MAX_TIMER = 2 ** 31 - 1;

/** The window's state now, moving from open to closed on its own when closesAt passes. */
function useWindowState(w: ReplyWindow | undefined): ReplyWindow['state'] {
  const [now, setNow] = useState(() => new Date());
  // biome-ignore lint/correctness/useExhaustiveDependencies: `now` re-arms the timer after a capped wait.
  useEffect(() => {
    const deadline = windowDeadline(w, new Date());
    if (!deadline) return;
    const wait = deadline.getTime() - Date.now();
    if (wait <= 0) return;
    const id = setTimeout(() => setNow(new Date()), Math.min(wait + 50, MAX_TIMER));
    return () => clearTimeout(id);
  }, [w, now]);
  return windowAt(w, now);
}

/** The pill that says whether free text can go now (spec 0020). Nothing for a channel without a window. */
function WindowPill({ state, window }: { state: ReplyWindow['state']; window: ReplyWindow | undefined }) {
  const { t } = useTranslation();
  const date = useDateText();
  if (state === 'none') return null;
  const open = state === 'open';
  const closesAt = window?.closesAt && window.closesAt.getTime() > Date.now() ? window.closesAt : null;
  const humanAgent = !closesAt ? (window?.humanAgentClosesAt ?? null) : null;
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
        : open && humanAgent
          ? t('conversations.window.humanAgentUntil', { date: date(humanAgent) })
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

/** A request to put the person in the reply or the note tab; each new `seq` is a new press. */
export interface ComposeRequest {
  kind: MessageKind;
  seq: number;
}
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
  /**
   * Puts the text in place of `/query`; `missing` names the variables left without a value, and
   * `options` are the reply's choices for the contact (spec 0062), if it has some.
   */
  onInsert: (text: string, missing: string[], options?: OptionsToSend) => void;
  onClose: () => void;
  bindKeys: (handler: MenuKeyHandler | null) => void;
}

/** A piece of the knowledge base under the AI's proposal: a page has its address. */
export interface AiSource {
  title: string;
  url: string | null;
}

/** What the composer passes to the AI menu (spec 0040): the draft and where the result goes. */
export interface AiMenuSlot {
  draft: string;
  kind: MessageKind;
  /** The AI's text: the composer offers to replace the draft with it or insert it below. A
   * suggested reply names the pieces of the knowledge base it leaned on (spec 0041). */
  onResult: (text: string, sources?: AiSource[]) => void;
  onError: (message: string) => void;
}

/** A text offered to the composer from outside it (the copilot's «Usar», spec 0041): a new key is a new offer. */
export interface ComposerOffer {
  key: number;
  text: string;
  sources: AiSource[];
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

/**
 * Applies a change to the box so that Ctrl+Z takes it back (spec 0039, chatwoot#10667): the
 * browser's own "insert text" keeps its undo history. Where it is missing (tests, old browsers)
 * the value is set and React is told through the input event.
 */
function applyEdit(area: HTMLTextAreaElement | null, e: Edit, fallback: (next: (v: string) => string) => void) {
  if (area) {
    area.focus();
    area.setSelectionRange(e.start, e.end);
    const inserted =
      typeof document.execCommand === 'function' && e.text !== '' && document.execCommand('insertText', false, e.text);
    if (inserted) {
      area.setSelectionRange(e.selStart, e.selEnd);
      return;
    }
  }
  fallback((v) => v.slice(0, e.start) + e.text + v.slice(e.end));
  requestAnimationFrame(() => {
    area?.focus();
    area?.setSelectionRange(e.selStart, e.selEnd);
  });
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
  aiMenu,
  unresolved,
  openReplies,
  compose,
  send,
  onTyping,
  files: filesSlot,
  mentionables,
  emailDefaults,
  draftKey,
  formatting = false,
  offer,
  replyTo,
  onCancelReply,
  signature,
  schedule,
}: {
  lastSeenSeq: number;
  disabledHint: string | null;
  window?: ReplyWindow;
  channel?: ChannelFeatures;
  /** Draws the template dialog; the page owns its data (components are props-only). */
  templatePicker?: (p: TemplatePickerSlot) => ReactNode;
  /** Draws the canned replies menu (spec 0024); without it, `/` is plain text. */
  replyMenu?: (p: ReplyMenuSlot) => ReactNode;
  /** Draws the AI menu (spec 0040); without it, the composer has none. */
  aiMenu?: (p: AiMenuSlot) => ReactNode;
  /** The variables still written in a text, as people read them; sending such a text asks first. */
  unresolved?: (text: string) => string[];
  /** Changes when the palette asks to insert a reply: opens the menu. */
  openReplies?: number;
  /** Alt + R or Alt + N (spec 0057): which tab to put the person in, with the editor focused. */
  compose?: ComposeRequest;
  send: (m: OutgoingMessage) => Promise<unknown>;
  /** Called as the person writes a reply, never a note: the contact may see them typing. */
  onTyping?: () => void;
  files?: ComposerFilesSlot;
  /** Who a note can mention (spec 0030): `@` opens the list. Without it, `@` is plain text. */
  mentionables?: readonly Mentionable[];
  /** In an email inbox (channel.email): To, subject and CC of the contact's last mail (spec 0035). */
  emailDefaults?: EmailDefaults | null;
  /** Where this conversation's draft is kept in the browser (spec 0039); without it, nowhere. */
  draftKey?: string;
  /** The channel can show formatting: replies are written in Markdown (spec 0039). */
  formatting?: boolean;
  /** A text to propose, as the AI menu's results are: the person uses it or not. */
  offer?: ComposerOffer | null;
  /** The message the reply answers (spec 0055), with its author's name; null for none. */
  replyTo?: { draft: ReplyDraft; name: string } | null;
  /** Takes the quote away: the person removed it or the message went. */
  onCancelReply?: () => void;
  /** The person's signature in the company (spec 0080): added below a reply, never a note. */
  signature?: ComposerSignature;
  /** Spec 0083: schedules the reply for later; without it there is no «Programar envío». */
  schedule?: (m: ScheduleToSend) => Promise<unknown>;
}) {
  const { t } = useTranslation();
  const [saved] = useState(() => (draftKey ? readDraft(draftKey) : { message: '', note: '' }));
  const [kind, setKind] = useState<MessageKind>(saved.note !== '' && saved.message === '' ? 'note' : 'message');
  const [body, setBody] = useState(saved.message || saved.note);
  const [toolbar, setToolbar] = useState(false);
  const [linking, setLinking] = useState<{ start: number; end: number } | null>(null);
  const [linkUrl, setLinkUrl] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const [picker, setPicker] = useState(false);
  const draftId = useRef(crypto.randomUUID());
  const templateDraftId = useRef(crypto.randomUUID());
  const [emojiOpen, setEmojiOpen] = useState(false);
  const voice = useVoiceRecorder();
  const scheduleId = useRef(crypto.randomUUID());
  const [scheduling, setScheduling] = useState<{ body: string; sendAt: Date; cancelOnReply: boolean } | null>(null);
  const [scheduleError, setScheduleError] = useState<string | undefined>();
  const state = useWindowState(window);
  const area = useRef<HTMLTextAreaElement>(null);
  const quotedId = replyTo?.draft.id;
  // Answering a message puts the person in the editor.
  useEffect(() => {
    if (quotedId) area.current?.focus();
  }, [quotedId]);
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
  // The choices for the contact (spec 0062); null while the message has none.
  const [opts, setOpts] = useState<OptionDraft[] | null>(null);
  const [listButton, setListButton] = useState('');
  const optionsId = useId();
  // The person's choice for this conversation; null follows where the signature starts on.
  const [signChoice, setSignChoice] = useState<boolean | null>(null);
  // What the AI proposed, waiting for the person to use it or not (spec 0040 §4).
  const [proposal, setProposal] = useState<string | null>(null);
  const [sources, setSources] = useState<AiSource[]>([]);
  const offered = useRef(offer?.key);
  useEffect(() => {
    if (!offer || offer.key === offered.current) return;
    offered.current = offer.key;
    setNotice(null);
    setProposal(offer.text);
    setSources(offer.sources);
  }, [offer]);

  // Alt + R and Alt + N: the reply or the note tab, ready to write.
  const composeSeen = useRef(compose?.seq);
  useEffect(() => {
    if (!compose || compose.seq === composeSeen.current) return;
    composeSeen.current = compose.seq;
    if (disabledHint) return;
    setKind(compose.kind);
    setMention(null);
    area.current?.focus();
  }, [compose, disabledHint]);

  // The palette's "Insert reply…": a `/` on a new line and the menu open.
  const asked = useRef(openReplies);
  useEffect(() => {
    if (openReplies === asked.current) return;
    asked.current = openReplies;
    if (!disabledHint) startReply();
  });

  // The draft follows every change, so another conversation or a reload finds it (spec 0039).
  useEffect(() => {
    if (draftKey) writeDraft(draftKey, kind === 'note' ? { message: '', note: body } : { message: body, note: '' });
  }, [draftKey, kind, body]);

  if (disabledHint) {
    return <p className="border-t p-4 text-sm text-muted-foreground">{disabledHint}</p>;
  }

  const templates = channel?.templates === true && templatePicker !== undefined;
  const closed = kind === 'message' && state === 'closed';
  const rich = formatting && kind === 'message';
  const canSign = kind === 'message' && signature !== undefined && signature.body.trim() !== '';
  const signed = canSign && (signChoice ?? signsByDefault(signature, channel?.email === true));
  // The signature counts toward the channel's limit (spec 0080 §5).
  const maxLength =
    (kind === 'message' && channel?.maxTextLength ? channel.maxTextLength : MAX_BODY) -
    (signed ? signatureLength(signature.body, rich) : 0);

  const menuOpen = replyMenu !== undefined && slash !== null && !closed;
  const mailing = channel?.email === true && kind === 'message';
  // Options go with a reply's text alone (spec 0062 §5): not in a note, a mail, or with files or a quote.
  const optionsAllowed = kind === 'message' && !mailing && !closed;
  const withOptions = opts !== null && optionsAllowed;
  const optionsAlone = !withOptions || (files.length === 0 && !replyTo);
  // A voice note goes as one more file (spec 0084): where files go and the browser records.
  const canVoice = filesSlot !== undefined && !withOptions && canRecordVoice();
  const ready = (text: string) =>
    withOptions ? optionsAlone && optionsReady(text, opts, listButton) : canSend(text, files);
  // A scheduled reply is text alone (spec 0083 §2): no files, options, quote or mail fields.
  const canSchedule =
    schedule !== undefined &&
    kind === 'message' &&
    !closed &&
    !mailing &&
    !withOptions &&
    files.length === 0 &&
    !replyTo;

  const selection = () => {
    const el = area.current;
    return { start: el?.selectionStart ?? body.length, end: el?.selectionEnd ?? body.length };
  };
  const edit = (e: Edit) => applyEdit(area.current, e, (f) => setBody((v) => f(v).slice(0, maxLength)));
  const mark = (m: Mark) => {
    const { start, end } = selection();
    edit(toggleMark(body, start, end, m));
  };
  const list = (ordered: boolean) => {
    const { start, end } = selection();
    edit(toggleList(body, start, end, ordered));
  };
  const askLink = () => {
    setLinking(selection());
    setLinkUrl('');
  };
  const putLink = () => {
    const url = linkUrl.trim();
    if (!linking) return;
    setLinking(null);
    if (!/^(https?:\/\/|mailto:|tel:)\S+$/i.test(url)) return;
    edit(insertLink(body, linking.start, linking.end, url));
  };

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
    const end = Math.max(caret, mention.start);
    const at = mention.start + text.length;
    setMention(null);
    setPicked((cur) => (cur.some((x) => x.userId === p.userId) ? cur : [...cur, p]));
    edit({ start: mention.start, end, text, selStart: at, selEnd: at });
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

  /** Puts the AI's text in place of the draft, or under it; Ctrl+Z takes it back. */
  const applyProposal = (mode: 'replace' | 'below') => {
    if (proposal === null) return;
    const text = mode === 'replace' || body.trim() === '' ? proposal : `${body.replace(/\s+$/, '')}\n\n${proposal}`;
    applyEdit(area.current, { start: 0, end: body.length, text, selStart: text.length, selEnd: text.length }, (next) =>
      setBody(next),
    );
    setProposal(null);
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

  const insert = (text: string, missing: string[], options?: OptionsToSend) => {
    if (!slash) return;
    if (options && options.items.length > 0 && optionsAllowed) {
      setOpts(options.items.map((o) => ({ title: o.title, description: o.description })));
      setListButton(options.listButton ?? '');
    }
    const caret = area.current?.selectionStart ?? body.length;
    const at = slash.start + text.length;
    setSlash(null);
    setInserted(missing);
    // Undo takes the inserted reply back and leaves what was written before it (spec 0039 §9).
    edit({ start: slash.start, end: Math.max(caret, slash.start), text, selStart: at, selEnd: at });
  };

  const submit = async (anyway = false) => {
    const text = body.trim();
    if (!ready(text) || busy || closed) return;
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
        body: signed ? withSignature(text, signature.body, rich) : text,
        ...(attachmentIds.length > 0 ? { attachmentIds } : {}),
        ...(mentioned.length > 0 ? { mentionIds: mentioned } : {}),
        ...(rich ? { format: 'markdown' as const } : {}),
        ...(mailing && mail ? { email: mail } : {}),
        ...(replyTo && !withOptions && canQuote(kind, replyTo.draft) ? { replyToMessageId: replyTo.draft.id } : {}),
        ...(withOptions ? { options: cleanOptions(opts, listButton) } : {}),
        clientMessageId: draftId.current,
        lastSeenSeq,
      });
      setBody('');
      setMail(null);
      setOpts(null);
      setListButton('');
      setFiles([]);
      setNotice(null);
      setInserted([]);
      setPicked([]);
      onCancelReply?.();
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

  const openSchedule = () => {
    const text = body.trim();
    if (!text || busy) return;
    setScheduleError(undefined);
    setScheduling({ body: text, sendAt: quickTime('in1h', new Date()), cancelOnReply: true });
  };

  const saveSchedule = async (v: { body: string; sendAt: Date; cancelOnReply: boolean }) => {
    if (!schedule) return;
    setBusy(true);
    setScheduleError(undefined);
    try {
      const text = v.body.trim();
      await schedule({
        body: signed ? withSignature(text, signature.body, rich) : text,
        ...(rich ? { format: 'markdown' as const } : {}),
        sendAt: v.sendAt,
        cancelOnReply: v.cancelOnReply,
        clientId: scheduleId.current,
      });
      setScheduling(null);
      setBody('');
      setInserted([]);
      scheduleId.current = crypto.randomUUID();
    } catch (e) {
      setScheduleError(
        t(
          e instanceof ScheduleError
            ? `conversations.scheduled.errors.${e.reason}`
            : 'conversations.scheduled.errors.other',
        ),
      );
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
        className={cn(
          'flex flex-col gap-2 border-t p-3 pb-[max(0.75rem,env(safe-area-inset-bottom))]',
          dragging && 'bg-muted/60 ring-2 ring-primary ring-inset',
        )}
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
          {kind === 'message' ? <WindowPill state={state} window={window} /> : null}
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
            {replyTo ? (
              <div className="flex items-start gap-2 rounded-md border-l-4 border-primary/60 bg-muted/60 px-2 py-1 text-xs">
                <ReplyIcon className="mt-0.5 size-3 shrink-0" aria-hidden="true" />
                <div className="min-w-0 flex-1">
                  <p className="font-medium">{t('conversations.thread.replyingTo', { name: replyTo.name })}</p>
                  <p className="line-clamp-2 text-muted-foreground">
                    {replyTo.draft.excerpt || t('conversations.thread.quoteFile')}
                  </p>
                  {kind === 'message' && channel && !channel.quote ? (
                    <p className="text-muted-foreground">{t('conversations.thread.quoteLocal')}</p>
                  ) : null}
                </div>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="size-6"
                  aria-label={t('conversations.thread.cancelReply')}
                  title={t('conversations.thread.cancelReply')}
                  onClick={() => onCancelReply?.()}
                >
                  <XIcon aria-hidden="true" />
                </Button>
              </div>
            ) : null}
            <ComposerFiles files={files} onRemove={removeFile} />
            <VoiceBar
              state={voice.state}
              onStop={voice.stop}
              onCancel={voice.cancel}
              onAttach={(file) => {
                addFiles([file]);
                voice.reset();
              }}
            />
            {withOptions ? (
              <>
                <OptionsEditor
                  id={optionsId}
                  items={opts}
                  listButton={listButton}
                  buttons={channel ? channel.options === true : null}
                  onChange={(items, button) => {
                    setOpts(items);
                    setListButton(button);
                  }}
                  onRemove={() => {
                    setOpts(null);
                    setListButton('');
                  }}
                />
                {optionsAlone ? null : (
                  <p role="status" className="text-xs text-amber-700 dark:text-amber-300">
                    {t('options.problems.alone')}
                  </p>
                )}
              </>
            ) : null}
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
            {rich && toolbar ? (
              <div
                role="toolbar"
                aria-label={t('conversations.composer.formatting')}
                className="flex flex-wrap items-center gap-0.5 rounded-md border bg-muted/40 p-0.5"
              >
                {(
                  [
                    ['bold', BoldIcon, 'Ctrl+B'],
                    ['italic', ItalicIcon, 'Ctrl+I'],
                    ['strike', StrikethroughIcon, 'Ctrl+Shift+X'],
                    ['code', CodeIcon, ''],
                  ] as const
                ).map(([m, Icon, keys]) => (
                  <Button
                    key={m}
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="size-7"
                    aria-label={t(`conversations.composer.format.${m}`)}
                    title={
                      keys
                        ? `${t(`conversations.composer.format.${m}`)} (${keys})`
                        : t(`conversations.composer.format.${m}`)
                    }
                    onMouseDown={(e) => e.preventDefault()}
                    onClick={() => mark(m)}
                  >
                    <Icon aria-hidden="true" />
                  </Button>
                ))}
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="size-7"
                  aria-label={t('conversations.composer.format.list')}
                  title={t('conversations.composer.format.list')}
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => list(false)}
                >
                  <ListIcon aria-hidden="true" />
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="size-7"
                  aria-label={t('conversations.composer.format.ordered')}
                  title={t('conversations.composer.format.ordered')}
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => list(true)}
                >
                  <ListOrderedIcon aria-hidden="true" />
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="size-7"
                  aria-label={t('conversations.composer.format.link')}
                  title={`${t('conversations.composer.format.link')} (${LINK_KEYS})`}
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={askLink}
                >
                  <LinkIcon aria-hidden="true" />
                </Button>
              </div>
            ) : null}
            {linking ? (
              <div className="flex items-center gap-2">
                <Input
                  autoFocus
                  type="url"
                  aria-label={t('conversations.composer.format.linkUrl')}
                  placeholder={t('conversations.composer.format.linkPlaceholder')}
                  value={linkUrl}
                  onChange={(e) => setLinkUrl(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') {
                      e.preventDefault();
                      putLink();
                    }
                    if (e.key === 'Escape') {
                      e.preventDefault();
                      setLinking(null);
                      area.current?.focus();
                    }
                  }}
                />
                <Button type="button" size="sm" onClick={putLink}>
                  {t('conversations.composer.format.addLink')}
                </Button>
                <Button type="button" size="sm" variant="ghost" onClick={() => setLinking(null)}>
                  {t('conversations.composer.format.cancel')}
                </Button>
              </div>
            ) : null}
            {proposal !== null ? (
              <section
                aria-label={t('conversations.composer.ai.proposal')}
                className="flex flex-col gap-2 rounded-md border border-primary/40 bg-primary/5 p-2"
              >
                <p className="max-h-48 overflow-y-auto whitespace-pre-wrap text-sm" data-testid="ai-proposal">
                  {proposal}
                </p>
                {sources.length > 0 ? (
                  <p className="text-xs text-muted-foreground" data-testid="ai-sources">
                    {t('conversations.composer.ai.sources')}:{' '}
                    {sources.map((s, i) => (
                      <span key={`${s.title}|${s.url ?? ''}`}>
                        {i > 0 ? ' · ' : null}
                        {s.url ? (
                          <a
                            href={s.url}
                            target="_blank"
                            rel="noreferrer noopener"
                            className="underline underline-offset-4"
                          >
                            {s.title}
                          </a>
                        ) : (
                          s.title
                        )}
                      </span>
                    ))}
                  </p>
                ) : null}
                <div className="flex flex-wrap justify-end gap-1">
                  <Button type="button" size="sm" variant="ghost" onClick={() => setProposal(null)}>
                    {t('conversations.composer.ai.discard')}
                  </Button>
                  {body.trim() !== '' ? (
                    <Button type="button" size="sm" variant="outline" onClick={() => applyProposal('below')}>
                      {t('conversations.composer.ai.below')}
                    </Button>
                  ) : null}
                  <Button type="button" size="sm" onClick={() => applyProposal('replace')}>
                    {body.trim() === '' ? t('conversations.composer.ai.use') : t('conversations.composer.ai.replace')}
                  </Button>
                </div>
              </section>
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
                if (e.key === 'Escape' && !modified && replyTo) {
                  // Escape takes the quote away (spec 0055 §9); the text stays.
                  e.preventDefault();
                  onCancelReply?.();
                  return;
                }
                if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
                  e.preventDefault();
                  void submit();
                  return;
                }
                const short = rich && (e.ctrlKey || e.metaKey) && !e.altKey ? shortcutMark(e.key, e.shiftKey) : null;
                if (short) {
                  e.preventDefault();
                  if (short === 'link') askLink();
                  else mark(short);
                }
              }}
            />
          </div>
        )}
        {signed ? (
          <section
            aria-label={t('replies.signature.preview')}
            className="border-l-2 pl-3 text-xs text-muted-foreground"
          >
            <p className="whitespace-pre-line">{signature.body.trim()}</p>
          </section>
        ) : null}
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
        {emojiOpen ? (
          <Suspense fallback={null}>
            <EmojiPicker
              onPick={(emoji) => {
                const { start, end } = selection();
                edit({ start, end, text: emoji, selStart: start + emoji.length, selEnd: start + emoji.length });
              }}
              onClose={() => {
                setEmojiOpen(false);
                area.current?.focus();
              }}
            />
          </Suspense>
        ) : null}
        {closed ? null : (
          <div className="flex flex-wrap items-center justify-end gap-2">
            <div className="mr-auto flex items-center gap-1">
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
                    aria-label={t('conversations.composer.attach')}
                    title={t('conversations.composer.attach')}
                    onClick={() => filePicker.current?.click()}
                  >
                    <PaperclipIcon aria-hidden="true" />
                  </Button>
                </>
              ) : null}
              {canVoice ? (
                <Button
                  type="button"
                  variant="ghost"
                  aria-label={t('conversations.voice.record')}
                  title={t('conversations.voice.record')}
                  disabled={voice.state.step === 'recording' || voice.state.step === 'recorded'}
                  onClick={() => void voice.start()}
                >
                  <MicIcon aria-hidden="true" />
                </Button>
              ) : null}
              <Button
                type="button"
                variant={emojiOpen ? 'secondary' : 'ghost'}
                aria-pressed={emojiOpen}
                aria-label={t('conversations.emoji.open')}
                title={t('conversations.emoji.open')}
                onClick={() => setEmojiOpen((on) => !on)}
              >
                <SmileIcon aria-hidden="true" />
              </Button>
            </div>
            {rich ? (
              <Button
                type="button"
                variant={toolbar ? 'secondary' : 'ghost'}
                aria-pressed={toolbar}
                aria-label={t('conversations.composer.formatting')}
                title={t('conversations.composer.formatting')}
                onClick={() => setToolbar((on) => !on)}
              >
                <TypeIcon aria-hidden="true" />
              </Button>
            ) : null}
            {canSign ? (
              <Button
                type="button"
                variant={signed ? 'secondary' : 'ghost'}
                aria-pressed={signed}
                aria-label={t('replies.signature.toggle')}
                title={signed ? t('replies.signature.toggleOn') : t('replies.signature.toggle')}
                onClick={() => setSignChoice(!signed)}
              >
                <SignatureIcon aria-hidden="true" />
              </Button>
            ) : null}
            {aiMenu
              ? aiMenu({
                  draft: body,
                  kind,
                  onResult: (text, from) => {
                    setNotice(null);
                    setProposal(text);
                    setSources(from ?? []);
                  },
                  onError: (message) => setNotice(message),
                })
              : null}
            {replyMenu ? (
              <Button type="button" variant="ghost" onClick={startReply}>
                <MessageSquareTextIcon aria-hidden="true" />
                {t('replies.menu.open')}
              </Button>
            ) : null}
            {optionsAllowed ? (
              <Button
                type="button"
                size="icon"
                variant={withOptions ? 'secondary' : 'ghost'}
                aria-pressed={withOptions}
                aria-label={t('options.open')}
                title={t('options.openHint')}
                onClick={() => {
                  if (withOptions) {
                    setOpts(null);
                    setListButton('');
                  } else {
                    setOpts([
                      { title: '', description: '' },
                      { title: '', description: '' },
                    ]);
                  }
                }}
              >
                <ListChecksIcon aria-hidden="true" />
              </Button>
            ) : null}
            {templates && kind === 'message' ? (
              <Button type="button" variant="ghost" onClick={() => setPicker(true)}>
                <FileTextIcon aria-hidden="true" />
                {t('conversations.templates.open')}
              </Button>
            ) : null}
            {canSchedule ? (
              <Button
                type="button"
                size="icon"
                variant="ghost"
                aria-label={t('conversations.scheduled.open')}
                title={t('conversations.scheduled.open')}
                disabled={busy || body.trim() === ''}
                onClick={openSchedule}
              >
                <CalendarClockIcon aria-hidden="true" />
              </Button>
            ) : null}
            <Button type="submit" disabled={busy || !ready(body.trim())}>
              {busy ? t('conversations.composer.sending') : t('conversations.composer.send')}
            </Button>
          </div>
        )}
      </form>
      {/* Outside the form: React events of the dialog's own form would bubble into this one. */}
      {templates ? templatePicker?.({ open: picker, onOpenChange: setPicker, send: sendTemplate }) : null}
      {scheduling ? (
        <Suspense fallback={null}>
          <ScheduleDialog
            open
            onOpenChange={(open) => {
              if (!open) setScheduling(null);
            }}
            initial={scheduling}
            busy={busy}
            error={scheduleError}
            onSubmit={(v) => void saveSchedule(v)}
          />
        </Suspense>
      ) : null}
    </>
  );
}
