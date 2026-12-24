import { Button } from '@omni/ui/components/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@omni/ui/components/dropdown-menu';
import { LoaderCircleIcon, SparklesIcon, XIcon } from 'lucide-react';
import { useRef } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { agentActions, REWRITE_STYLES, unavailable } from '../../domain/ai';
import { type AiAction, useAiAction } from '../hooks/mutations';
import { useAiSummary } from '../hooks/queries';
import { errorText } from '../view-models/messages';

loadLazyTexts();

/** What the composer gives the AI menu (spec 0040 §9). */
export interface ComposerAiMenuProps {
  conversationId: string;
  /** The draft as it is now. */
  draft: string;
  /** A note can be rewritten; only a reply can be suggested. */
  kind: 'message' | 'note';
  /** The AI's text, for the composer to offer: replace, insert below or discard, with the
   * pieces of the knowledge base a suggested reply leaned on (spec 0041). */
  onResult: (text: string, sources?: { title: string; url: string | null }[]) => void;
  /** A failure, in words. */
  onError: (message: string) => void;
}

/** The IA button of the reply box: rewrite the draft or suggest a reply. Nothing is sent. */
export function ComposerAiMenu({ conversationId, draft, kind, onResult, onError }: ComposerAiMenuProps) {
  const { t } = useTranslation();
  const summary = useAiSummary().data;
  const action = useAiAction(conversationId);
  const abort = useRef<AbortController | null>(null);
  const can = agentActions(summary);
  if (!can.rewrite && !(can.reply && kind === 'message')) return null;
  const blocked = summary ? unavailable(summary) : null;
  const empty = draft.trim() === '';

  const run = (a: AiAction) => {
    abort.current?.abort();
    const ctl = new AbortController();
    abort.current = ctl;
    action.mutate(
      { action: a, signal: ctl.signal },
      {
        onSuccess: (r) => {
          if (ctl.signal.aborted) return;
          if (typeof r === 'string') onResult(r);
          else
            onResult(
              r.text,
              r.sources.map((s) => ({ title: s.title, url: s.url })),
            );
        },
        onError: (err) => {
          if (!ctl.signal.aborted) onError(errorText(t, err));
        },
      },
    );
  };

  if (action.isPending) {
    return (
      <Button
        type="button"
        variant="ghost"
        aria-label={t('ai.composer.cancel')}
        title={t('ai.composer.working')}
        onClick={() => {
          abort.current?.abort();
          action.reset();
        }}
      >
        <LoaderCircleIcon aria-hidden="true" className="animate-spin" />
        <span className="sr-only" role="status">
          {t('ai.composer.working')}
        </span>
        <XIcon aria-hidden="true" />
      </Button>
    );
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button type="button" variant="ghost" title={t('ai.composer.open')}>
          <SparklesIcon aria-hidden="true" />
          {t('ai.composer.open')}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {blocked ? (
          <DropdownMenuLabel className="max-w-64 font-normal text-muted-foreground text-xs">
            {blocked === 'disabled'
              ? t('ai.errors.disabled')
              : blocked === 'budget'
                ? t('ai.errors.budget')
                : t('ai.errors.daily')}
          </DropdownMenuLabel>
        ) : null}
        {can.rewrite ? (
          <>
            <DropdownMenuLabel>{empty ? t('ai.composer.needsDraft') : t('ai.composer.rewrite')}</DropdownMenuLabel>
            {REWRITE_STYLES.map((s) => (
              <DropdownMenuItem
                key={s}
                disabled={empty || blocked !== null}
                onSelect={() => run({ kind: 'rewrite', text: draft, style: s })}
              >
                {t(`ai.composer.styles.${s}`)}
              </DropdownMenuItem>
            ))}
          </>
        ) : null}
        {can.reply && kind === 'message' ? (
          <>
            {can.rewrite ? <DropdownMenuSeparator /> : null}
            <DropdownMenuItem disabled={blocked !== null} onSelect={() => run({ kind: 'reply' })}>
              <SparklesIcon aria-hidden="true" />
              {t('ai.composer.suggest')}
            </DropdownMenuItem>
          </>
        ) : null}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
