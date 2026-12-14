import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { Textarea } from '@omni/ui/components/textarea';
import { ClockIcon, FileTextIcon } from 'lucide-react';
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

export function Composer({
  lastSeenSeq,
  disabledHint,
  window,
  channel,
  templatePicker,
  send,
}: {
  lastSeenSeq: number;
  disabledHint: string | null;
  window?: ReplyWindow;
  channel?: ChannelFeatures;
  /** Draws the template dialog; the page owns its data (components are props-only). */
  templatePicker?: (p: TemplatePickerSlot) => ReactNode;
  send: (m: OutgoingMessage) => Promise<unknown>;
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

  if (disabledHint) {
    return <p className="border-t p-4 text-sm text-muted-foreground">{disabledHint}</p>;
  }

  const templates = channel?.templates === true && templatePicker !== undefined;
  const closed = kind === 'message' && state === 'closed';
  const maxLength = kind === 'message' && channel?.maxTextLength ? channel.maxTextLength : MAX_BODY;

  const submit = async () => {
    const text = body.trim();
    if (!text || busy || closed) return;
    setBusy(true);
    setError(null);
    try {
      await send({ kind, body: text, clientMessageId: draftId.current, lastSeenSeq });
      setBody('');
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
          <Textarea
            aria-label={t('conversations.composer.label')}
            value={body}
            maxLength={maxLength}
            rows={3}
            placeholder={
              kind === 'note' ? t('conversations.composer.notePlaceholder') : t('conversations.composer.placeholder')
            }
            onChange={(e) => setBody(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
                e.preventDefault();
                void submit();
              }
            }}
          />
        )}
        {error ? <FormError message={errorMessage(t, error)} /> : null}
        {closed ? null : (
          <div className="flex items-center justify-end gap-2">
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
