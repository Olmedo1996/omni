import { Button } from '@omni/ui/components/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { FormError } from '@omni/ui/components/form-alert';
import { Skeleton } from '@omni/ui/components/skeleton';
import { useQueryClient } from '@tanstack/react-query';
import { AlertTriangleIcon } from 'lucide-react';
import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';

import { useTranslateMessage } from '@/shared/i18n/message';

import { MacroChangedError } from '../../domain/errors';
import { type Macro, type MacroApplication, resolvedBy } from '../../domain/reply';
import { useApplyMacro } from '../hooks/mutations';
import { MACROS_KEY, useMacroPreview } from '../hooks/queries';
import { useActionText } from '../view-models/actions';
import { errorMessage, problemMessage, problemsByIndex } from '../view-models/messages';

/**
 * The preview of a macro on one conversation, with Apply (spec 0024 §4). The idempotency key is
 * made when the dialog opens, so a double click or a retry applies the macro once.
 */
export function MacroPreviewDialog({
  conversationId,
  macro,
  open,
  onOpenChange,
  onApplied,
  onResolved,
}: {
  conversationId: string;
  macro: Macro | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onApplied?: (macro: Macro, result: MacroApplication) => void;
  /** Applying it resolved the conversation (spec 0026 §4: the inbox opens the next). */
  onResolved?: () => void;
}) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const qc = useQueryClient();
  const macroId = macro?.id ?? '';
  const preview = useMacroPreview(conversationId, macroId, open);
  const apply = useApplyMacro(conversationId);
  const text = useActionText();
  const key = useRef('');

  // A new key each time the dialog opens; the result of the last try goes with it.
  const { reset } = apply;
  useEffect(() => {
    if (open) {
      key.current = crypto.randomUUID();
      reset();
    }
  }, [open, reset]);

  const run = () => {
    const p = preview.data;
    if (!macro || !p || apply.isPending) return;
    apply.mutate(
      { macroId: macro.id, key: key.current, version: p.macroVersion },
      {
        onSuccess: (result) => {
          onOpenChange(false);
          onApplied?.(macro, result);
          if (resolvedBy(result)) onResolved?.();
        },
        onError: (err) => {
          if (err instanceof MacroChangedError) {
            // The macro changed: read it and its preview again, with a new key.
            key.current = crypto.randomUUID();
            void qc.invalidateQueries({ queryKey: MACROS_KEY });
          }
        },
      },
    );
  };

  const problems = problemsByIndex(apply.error);
  const p = preview.data;
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent closeLabel={t('replies.preview.cancel')}>
        <DialogTitle>{t('replies.preview.title', { name: macro?.name ?? '' })}</DialogTitle>
        <DialogDescription>{t('replies.preview.description')}</DialogDescription>
        {preview.isPending ? (
          <div className="flex flex-col gap-2" aria-busy="true">
            <span className="sr-only">{t('replies.preview.loading')}</span>
            <Skeleton className="h-5 w-full" />
            <Skeleton className="h-5 w-2/3" />
          </div>
        ) : preview.isError ? (
          <FormError message={translate(errorMessage(preview.error))} />
        ) : p ? (
          <>
            <ol className="flex flex-col gap-2 text-sm" aria-label={t('replies.macros.title')}>
              {p.actions.map((a) => {
                const problem = a.problem ?? problems.get(a.index)?.reason ?? null;
                return (
                  <li key={a.index} className="flex flex-col gap-1 rounded-md border px-3 py-2">
                    <span className="whitespace-pre-wrap break-words">{text(a.action)}</span>
                    {problem ? (
                      <span className="flex items-start gap-1 text-xs text-destructive">
                        <AlertTriangleIcon className="mt-0.5 size-3 shrink-0" aria-hidden="true" />
                        {translate(problemMessage(problem, a.missing))}
                      </span>
                    ) : null}
                  </li>
                );
              })}
            </ol>
            {!p.applicable ? <p className="text-sm text-destructive">{t('replies.preview.notApplicable')}</p> : null}
          </>
        ) : null}
        {apply.error && !(apply.error instanceof MacroChangedError && preview.isFetching) ? (
          <FormError message={translate(errorMessage(apply.error))} />
        ) : null}
        <div className="flex justify-end gap-2">
          <Button type="button" variant="ghost" onClick={() => onOpenChange(false)}>
            {t('replies.preview.cancel')}
          </Button>
          <Button type="button" disabled={!p?.applicable || apply.isPending || preview.isFetching} onClick={run}>
            {apply.isPending ? t('replies.preview.applying') : t('replies.preview.apply')}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
