import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { Label } from '@omni/ui/components/label';
import { Skeleton } from '@omni/ui/components/skeleton';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { BookPlusIcon, RotateCcwIcon } from 'lucide-react';
import { useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useSaveWritten } from '@/modules/knowledge';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { agentActions } from '../../domain/ai';
import { useProposeFaq } from '../hooks/mutations';
import { useAiSummary } from '../hooks/queries';
import { errorText } from '../view-models/messages';

loadLazyTexts();

const MAX_QUESTION = 500;
const MAX_ANSWER = 5000;

export interface FaqButtonProps {
  conversationId: string;
  /** The person manages the knowledge base and the conversation is resolved. */
  canCreate: boolean;
}

/**
 * «Crear FAQ con IA» of a resolved conversation (spec 0041 §4): the AI proposes a question and
 * its answer; the person edits them and saves them as a FAQ of the knowledge base.
 */
export function FaqButton({ conversationId, canCreate }: FaqButtonProps) {
  const { t } = useTranslation();
  const can = agentActions(useAiSummary(canCreate).data).copilot;
  const propose = useProposeFaq(conversationId);
  const save = useSaveWritten();
  const abort = useRef<AbortController | null>(null);
  const [open, setOpen] = useState(false);
  const [question, setQuestion] = useState('');
  const [answer, setAnswer] = useState('');
  const [publish, setPublish] = useState(true);
  const [saved, setSaved] = useState(false);
  const answerId = useId();
  if (!canCreate || !can) return null;

  const run = () => {
    abort.current?.abort();
    const ctl = new AbortController();
    abort.current = ctl;
    setSaved(false);
    save.reset();
    propose.mutate(
      { signal: ctl.signal },
      {
        onSuccess: (f) => {
          setQuestion(f.question);
          setAnswer(f.answer);
        },
      },
    );
  };
  const q = question.trim();
  const a = answer.trim();
  const valid = q.length > 0 && q.length <= MAX_QUESTION && a.length > 0 && a.length <= MAX_ANSWER;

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
        <BookPlusIcon aria-hidden="true" />
        {t('ai.faq.open')}
      </Button>
      <Dialog
        open={open}
        onOpenChange={(o) => {
          if (!o) abort.current?.abort();
          setOpen(o);
        }}
      >
        <DialogContent closeLabel={t('ai.faq.close')}>
          <DialogTitle>{t('ai.faq.title')}</DialogTitle>
          <DialogDescription>{t('ai.faq.hint')}</DialogDescription>
          {propose.isPending ? (
            <div className="flex flex-col gap-2" aria-busy="true">
              <span className="sr-only" role="status">
                {t('ai.faq.working')}
              </span>
              <Skeleton className="h-9 w-full" />
              <Skeleton className="h-24 w-full" />
            </div>
          ) : propose.isError ? (
            <FormError message={errorText(t, propose.error)} />
          ) : (
            <form
              className="flex flex-col gap-3"
              onSubmit={(e) => {
                e.preventDefault();
                if (!valid || saved) return;
                save.mutate(
                  { id: null, version: 0, fields: { kind: 'faq', title: q, body: a, publish } },
                  { onSuccess: () => setSaved(true) },
                );
              }}
            >
              <TextField
                id={`${answerId}-q`}
                label={t('ai.faq.question')}
                value={question}
                maxLength={MAX_QUESTION}
                onChange={(e) => setQuestion(e.target.value)}
              />
              <div className="flex flex-col gap-1.5">
                <Label htmlFor={answerId}>{t('ai.faq.answer')}</Label>
                <Textarea
                  id={answerId}
                  value={answer}
                  rows={6}
                  maxLength={MAX_ANSWER}
                  onChange={(e) => setAnswer(e.target.value)}
                />
              </div>
              <CheckboxField
                id={`${answerId}-p`}
                label={t('ai.faq.publish')}
                checked={publish}
                onCheckedChange={setPublish}
              />
              {!valid ? <p className="text-xs text-muted-foreground">{t('ai.faq.invalid')}</p> : null}
              {save.isError ? <FormError message={t('ai.faq.saveError')} /> : null}
              {saved ? <FormStatus>{t('ai.faq.saved')}</FormStatus> : null}
              <div className="flex flex-wrap justify-end gap-2">
                <Button type="button" variant="ghost" disabled={save.isPending} onClick={run}>
                  <RotateCcwIcon aria-hidden="true" />
                  {t('ai.faq.retry')}
                </Button>
                <Button type="submit" disabled={!valid || save.isPending || saved}>
                  {t('ai.faq.save')}
                </Button>
              </div>
            </form>
          )}
        </DialogContent>
      </Dialog>
    </>
  );
}
