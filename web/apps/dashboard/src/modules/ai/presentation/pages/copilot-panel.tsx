import { Button } from '@omni/ui/components/button';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Textarea } from '@omni/ui/components/textarea';
import { CopyIcon, CornerDownLeftIcon, RotateCcwIcon, SendIcon } from 'lucide-react';
import { type ReactNode, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { agentActions, COPILOT_STARTERS, MAX_COPILOT_CHARS, type ReplySource } from '../../domain/ai';
import { useAskCopilot, useClearCopilot } from '../hooks/mutations';
import { useAiSummary, useCopilotHistory } from '../hooks/queries';
import { errorText } from '../view-models/messages';

loadLazyTexts();

export interface CopilotPanelProps {
  conversationId: string;
  /** «Usar»: proposes the answer in the composer, with its sources. */
  onUse: (text: string, sources: { title: string; url: string | null }[]) => void;
  /** Draws the frame of the section around the copilot (the panel owns it). */
  frame: (body: ReactNode) => ReactNode;
}

function Sources({ sources }: { sources: ReplySource[] }) {
  const { t } = useTranslation();
  if (sources.length === 0) return null;
  return (
    <p className="text-xs text-muted-foreground" data-testid="copilot-sources">
      {t('ai.copilot.sources')}:{' '}
      {sources.map((s, i) => (
        <span key={s.sourceId}>
          {i > 0 ? ' · ' : null}
          {s.url ? (
            <a href={s.url} target="_blank" rel="noreferrer noopener" className="underline underline-offset-4">
              {s.title}
            </a>
          ) : (
            s.title
          )}
        </span>
      ))}
    </p>
  );
}

function Answer({
  text,
  sources,
  onUse,
  onCopied,
}: {
  text: string;
  sources: ReplySource[];
  onUse: CopilotPanelProps['onUse'];
  onCopied: () => void;
}) {
  const { t } = useTranslation();
  return (
    <li className="flex flex-col gap-1.5 rounded-md border bg-muted/30 p-2" data-testid="copilot-answer">
      <span className="text-xs font-medium text-muted-foreground">{t('ai.copilot.ai')}</span>
      <p className="whitespace-pre-wrap">{text}</p>
      <Sources sources={sources} />
      <div className="flex flex-wrap justify-end gap-1">
        <Button
          type="button"
          size="sm"
          variant="ghost"
          onClick={() => {
            void navigator.clipboard?.writeText(text).then(onCopied);
          }}
        >
          <CopyIcon aria-hidden="true" />
          {t('ai.copilot.copy')}
        </Button>
        <Button
          type="button"
          size="sm"
          variant="outline"
          onClick={() =>
            onUse(
              text,
              sources.map((s) => ({ title: s.title, url: s.url })),
            )
          }
        >
          <CornerDownLeftIcon aria-hidden="true" />
          {t('ai.copilot.use')}
        </Button>
      </div>
    </li>
  );
}

/**
 * The copilot of a conversation (spec 0041 §9): a chat with the AI about this conversation and
 * the knowledge base, with starters, sources as links, «Usar» into the composer and «Nuevo chat».
 * It only answers: nothing is sent or changed. Each person sees their own chat.
 */
export function CopilotPanel({ conversationId, onUse, frame }: CopilotPanelProps) {
  const { t } = useTranslation();
  const can = agentActions(useAiSummary().data).copilot;
  const history = useCopilotHistory(conversationId, can);
  const ask = useAskCopilot(conversationId);
  const clear = useClearCopilot(conversationId);
  const [message, setMessage] = useState('');
  const [notice, setNotice] = useState('');
  const abort = useRef<AbortController | null>(null);
  const end = useRef<HTMLLIElement>(null);
  const turns = history.data ?? [];
  const asking = ask.isPending ? ask.variables?.message : undefined;

  // A new answer or question scrolls into view.
  // biome-ignore lint/correctness/useExhaustiveDependencies: the length and the pending question are the triggers.
  useEffect(() => {
    end.current?.scrollIntoView?.({ block: 'nearest' });
  }, [turns.length, asking]);
  useEffect(() => () => abort.current?.abort(), []);

  if (!can) return null;

  const send = (text: string) => {
    const q = text.trim();
    if (q === '' || q.length > MAX_COPILOT_CHARS || ask.isPending) return;
    abort.current?.abort();
    const ctl = new AbortController();
    abort.current = ctl;
    setNotice('');
    ask.mutate({ message: q, signal: ctl.signal }, { onSuccess: () => setMessage('') });
  };
  const tooLong = message.trim().length > MAX_COPILOT_CHARS;

  return frame(
    <div className="flex flex-col gap-3" data-testid="copilot">
      <p className="text-xs text-muted-foreground">{t('ai.copilot.hint')}</p>
      {history.isPending ? (
        <Skeleton className="h-16 w-full" />
      ) : history.isError ? (
        <div className="flex flex-col items-start gap-2">
          <p className="text-muted-foreground">{t('ai.copilot.loadError')}</p>
          <Button type="button" size="sm" variant="outline" onClick={() => void history.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : turns.length === 0 && !asking ? (
        <div className="flex flex-col gap-2">
          <p className="text-muted-foreground">{t('ai.copilot.empty')}</p>
          <div className="flex flex-wrap gap-1">
            {COPILOT_STARTERS.map((s) => (
              <Button
                key={s}
                type="button"
                size="sm"
                variant="outline"
                disabled={ask.isPending}
                onClick={() => send(t(`ai.copilot.starters.${s}.ask`))}
              >
                {t(`ai.copilot.starters.${s}.label`)}
              </Button>
            ))}
          </div>
        </div>
      ) : (
        <ol className="flex max-h-96 flex-col gap-2 overflow-y-auto" aria-label={t('ai.copilot.title')}>
          {turns.map((turn) =>
            turn.role === 'user' ? (
              <li key={turn.id} className="ml-6 flex flex-col gap-0.5 rounded-md bg-primary/10 p-2">
                <span className="text-xs font-medium text-muted-foreground">{t('ai.copilot.you')}</span>
                <p className="whitespace-pre-wrap">{turn.content}</p>
              </li>
            ) : (
              <Answer
                key={turn.id}
                text={turn.content}
                sources={turn.sources}
                onUse={onUse}
                onCopied={() => setNotice(t('ai.copilot.copied'))}
              />
            ),
          )}
          {asking ? (
            <>
              <li className="ml-6 flex flex-col gap-0.5 rounded-md bg-primary/10 p-2">
                <span className="text-xs font-medium text-muted-foreground">{t('ai.copilot.you')}</span>
                <p className="whitespace-pre-wrap">{asking}</p>
              </li>
              <li className="flex flex-col gap-2" aria-busy="true">
                <span className="sr-only" role="status">
                  {t('ai.copilot.working')}
                </span>
                <Skeleton className="h-4 w-full" />
                <Skeleton className="h-4 w-2/3" />
              </li>
            </>
          ) : null}
          <li ref={end} aria-hidden="true" />
        </ol>
      )}
      {ask.isError ? <FormError message={errorText(t, ask.error)} /> : null}
      {clear.isError ? <FormError message={errorText(t, clear.error)} /> : null}
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      <form
        className="flex flex-col gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          send(message);
        }}
      >
        <Textarea
          aria-label={t('ai.copilot.label')}
          placeholder={t('ai.copilot.placeholder')}
          value={message}
          rows={2}
          aria-invalid={tooLong ? true : undefined}
          onChange={(e) => setMessage(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
              e.preventDefault();
              send(message);
            }
          }}
        />
        {tooLong ? <FormError message={t('ai.copilot.tooLong', { max: MAX_COPILOT_CHARS })} /> : null}
        <div className="flex flex-wrap items-center justify-end gap-1">
          {turns.length > 0 ? (
            <Button
              type="button"
              size="sm"
              variant="ghost"
              className="mr-auto"
              disabled={clear.isPending || ask.isPending}
              onClick={() => clear.mutate()}
            >
              <RotateCcwIcon aria-hidden="true" />
              {t('ai.copilot.newChat')}
            </Button>
          ) : null}
          <Button type="submit" size="sm" disabled={message.trim() === '' || tooLong || ask.isPending}>
            <SendIcon aria-hidden="true" />
            {t('ai.copilot.send')}
          </Button>
        </div>
      </form>
    </div>,
  );
}
