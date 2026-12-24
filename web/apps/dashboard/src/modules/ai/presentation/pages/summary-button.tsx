import { Button } from '@omni/ui/components/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { Skeleton } from '@omni/ui/components/skeleton';
import { CopyIcon, NotebookPenIcon, RotateCcwIcon, SparklesIcon } from 'lucide-react';
import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { agentActions } from '../../domain/ai';
import { useAiAction } from '../hooks/mutations';
import { useAiSummary } from '../hooks/queries';
import { errorText } from '../view-models/messages';

loadLazyTexts();

export interface SummaryButtonProps {
  conversationId: string;
  /** Saves the summary as an internal note of the conversation. */
  onSaveNote: (text: string) => Promise<unknown>;
}

/** «Resumir» of the conversation header (spec 0040 §9): a summary to copy or keep as a note. */
export function SummaryButton({ conversationId, onSaveNote }: SummaryButtonProps) {
  const { t } = useTranslation();
  const can = agentActions(useAiSummary().data);
  const action = useAiAction(conversationId);
  const abort = useRef<AbortController | null>(null);
  const [open, setOpen] = useState(false);
  const [notice, setNotice] = useState('');
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<unknown>(null);
  if (!can.summary) return null;

  const run = () => {
    abort.current?.abort();
    const ctl = new AbortController();
    abort.current = ctl;
    setNotice('');
    setSaveError(null);
    action.mutate({ action: { kind: 'summary' }, signal: ctl.signal });
  };
  const text = typeof action.data === 'string' ? action.data : (action.data?.text ?? '');

  return (
    <>
      <Button
        type="button"
        size="sm"
        variant="ghost"
        onClick={() => {
          setOpen(true);
          run();
        }}
      >
        <SparklesIcon aria-hidden="true" />
        {t('ai.summary.open')}
      </Button>
      <Dialog
        open={open}
        onOpenChange={(o) => {
          if (!o) abort.current?.abort();
          setOpen(o);
        }}
      >
        <DialogContent closeLabel={t('ai.summary.close')}>
          <DialogTitle>{t('ai.summary.title')}</DialogTitle>
          <DialogDescription>{t('ai.summary.hint')}</DialogDescription>
          {action.isPending ? (
            <div className="flex flex-col gap-2" aria-busy="true">
              <span className="sr-only" role="status">
                {t('ai.summary.working')}
              </span>
              {[0, 1, 2].map((i) => (
                <Skeleton key={i} className="h-4 w-full" />
              ))}
            </div>
          ) : action.isError ? (
            <FormError message={errorText(t, action.error)} />
          ) : (
            <p className="whitespace-pre-wrap text-sm" data-testid="ai-summary-text">
              {text}
            </p>
          )}
          {saveError ? <FormError message={errorText(t, saveError)} /> : null}
          {notice ? <FormStatus>{notice}</FormStatus> : null}
          <div className="flex flex-wrap justify-end gap-2">
            <Button type="button" variant="ghost" disabled={action.isPending} onClick={run}>
              <RotateCcwIcon aria-hidden="true" />
              {t('ai.summary.retry')}
            </Button>
            <Button
              type="button"
              variant="outline"
              disabled={text === '' || action.isPending}
              onClick={() => {
                void navigator.clipboard?.writeText(text).then(() => setNotice(t('ai.summary.copied')));
              }}
            >
              <CopyIcon aria-hidden="true" />
              {t('ai.summary.copy')}
            </Button>
            <Button
              type="button"
              disabled={text === '' || action.isPending || saving}
              onClick={() => {
                setSaving(true);
                setSaveError(null);
                onSaveNote(text)
                  .then(() => setNotice(t('ai.summary.noteSaved')))
                  .catch(setSaveError)
                  .finally(() => setSaving(false));
              }}
            >
              <NotebookPenIcon aria-hidden="true" />
              {t('ai.summary.saveNote')}
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}
