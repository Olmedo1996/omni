import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { Textarea } from '@omni/ui/components/textarea';
import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { MessageKind, OutgoingMessage } from '../../domain/conversation';
import { NewMessagesError } from '../../domain/errors';
import { errorMessage } from '../view-models/messages';

/**
 * Reply or internal note. The draft keeps one `clientMessageId` until it is sent, so a retry after a
 * timeout never duplicates the message (spec 0012). A 409 new_messages keeps the text.
 */
export function Composer({
  lastSeenSeq,
  disabledHint,
  send,
}: {
  lastSeenSeq: number;
  disabledHint: string | null;
  send: (m: OutgoingMessage) => Promise<unknown>;
}) {
  const { t } = useTranslation();
  const [kind, setKind] = useState<MessageKind>('message');
  const [body, setBody] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const draftId = useRef(crypto.randomUUID());

  if (disabledHint) {
    return <p className="border-t p-4 text-sm text-muted-foreground">{disabledHint}</p>;
  }

  const submit = async () => {
    const text = body.trim();
    if (!text || busy) return;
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

  return (
    <form
      className="flex flex-col gap-2 border-t p-3"
      onSubmit={(e) => {
        e.preventDefault();
        void submit();
      }}
    >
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
      <Textarea
        aria-label={t('conversations.composer.label')}
        value={body}
        maxLength={20000}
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
      {error ? <FormError message={errorMessage(t, error)} /> : null}
      <div className="flex justify-end">
        <Button type="submit" disabled={busy || body.trim() === ''}>
          {busy ? t('conversations.composer.sending') : t('conversations.composer.send')}
        </Button>
      </div>
    </form>
  );
}
