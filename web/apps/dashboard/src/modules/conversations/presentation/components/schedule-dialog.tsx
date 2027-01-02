import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { Field, FieldLabel } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { fromLocalInput, QUICK_TIMES, quickTime, toLocalInput } from '@/shared/time/quick-times';

import { validSendAt } from '../../domain/scheduled';

export interface ScheduleValue {
  body: string;
  sendAt: Date;
  cancelOnReply: boolean;
}

/**
 * «Programar envío» (spec 0083): when the reply goes, and whether a message of the contact
 * skips it. Editing one that waits also changes its text.
 */
export function ScheduleDialog({
  open,
  onOpenChange,
  initial,
  editBody,
  busy,
  error,
  onSubmit,
  now = () => new Date(),
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  initial: ScheduleValue;
  /** Shows the text to change it: editing one already scheduled. */
  editBody?: boolean;
  busy?: boolean;
  error?: string;
  onSubmit: (v: ScheduleValue) => void;
  now?: () => Date;
}) {
  const { t } = useTranslation();
  const [body, setBody] = useState(initial.body);
  const [when, setWhen] = useState(toLocalInput(initial.sendAt));
  const [cancelOnReply, setCancelOnReply] = useState(initial.cancelOnReply);
  const [invalid, setInvalid] = useState(false);

  useEffect(() => {
    if (!open) return;
    setBody(initial.body);
    setWhen(toLocalInput(initial.sendAt));
    setCancelOnReply(initial.cancelOnReply);
    setInvalid(false);
  }, [open, initial]);

  const submit = () => {
    const at = fromLocalInput(when);
    if (!at || !validSendAt(at, now()) || !body.trim()) {
      setInvalid(true);
      return;
    }
    onSubmit({ body, sendAt: at, cancelOnReply });
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent closeLabel={t('conversations.scheduled.close')}>
        <DialogTitle>{t(editBody ? 'conversations.scheduled.editTitle' : 'conversations.scheduled.title')}</DialogTitle>
        <DialogDescription>{t('conversations.scheduled.description')}</DialogDescription>
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            submit();
          }}
        >
          {editBody ? (
            <Field>
              <FieldLabel htmlFor="schedule-body">{t('conversations.scheduled.body')}</FieldLabel>
              <Textarea id="schedule-body" rows={4} value={body} onChange={(e) => setBody(e.target.value)} />
            </Field>
          ) : null}
          <div className="flex flex-wrap gap-2">
            {QUICK_TIMES.map((q) => (
              <Button
                key={q}
                type="button"
                size="sm"
                variant="outline"
                onClick={() => {
                  setWhen(toLocalInput(quickTime(q, now())));
                  setInvalid(false);
                }}
              >
                {t(`conversations.scheduled.quick.${q}`)}
              </Button>
            ))}
          </div>
          <TextField
            id="schedule-when"
            type="datetime-local"
            label={t('conversations.scheduled.when')}
            value={when}
            onChange={(e) => {
              setWhen(e.target.value);
              setInvalid(false);
            }}
            error={invalid ? t('conversations.scheduled.invalid') : undefined}
          />
          <CheckboxField
            id="schedule-cancel-on-reply"
            label={t('conversations.scheduled.cancelOnReply')}
            checked={cancelOnReply}
            onCheckedChange={setCancelOnReply}
          />
          {error ? <FormError message={error} /> : null}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={() => onOpenChange(false)}>
              {t('conversations.scheduled.cancel')}
            </Button>
            <Button type="submit" disabled={busy}>
              {t(editBody ? 'conversations.scheduled.save' : 'conversations.scheduled.submit')}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
