import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { Field, FieldDescription, FieldLabel } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { SelectField, type SelectOption } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { fromLocalInput, QUICK_TIMES, type QuickTime, quickTime, toLocalInput } from '@/shared/time/quick-times';

import { type DueProblem, dueProblem, NOTE_MAX } from '../../domain/reminder';
import { dueKey } from '../view-models/messages';

export interface ReminderDraft {
  dueAt: Date;
  note: string;
  userId: string | null;
  onlyIfNoReply: boolean;
}

type Choice = QuickTime | 'custom';

/**
 * «Recordarme» (spec 0052 §9): when (quick choices or a date), a note, for whom and «solo si el
 * cliente no responde». To move a reminder it shows only the time and the note.
 */
export function ReminderDialog({
  open,
  onOpenChange,
  moving,
  initial,
  people,
  pending,
  error,
  onSubmit,
  now = () => new Date(),
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Changing the time of a reminder: no person nor «solo si no responde». */
  moving?: boolean;
  initial?: { dueAt: Date; note: string };
  /** The other members who see the conversation; empty hides the choice. */
  people: readonly SelectOption[];
  pending: boolean;
  /** The message of a failed save. */
  error?: string;
  onSubmit: (d: ReminderDraft) => void;
  now?: () => Date;
}) {
  const { t } = useTranslation();
  const [choice, setChoice] = useState<Choice>(initial ? 'custom' : 'in1h');
  const [at, setAt] = useState(() => toLocalInput(initial?.dueAt ?? quickTime('tomorrow9', now())));
  const [note, setNote] = useState(initial?.note ?? '');
  const [person, setPerson] = useState('me');
  const [onlyIfNoReply, setOnlyIfNoReply] = useState(false);
  const [problem, setProblem] = useState<DueProblem>(null);

  function submit() {
    const due = choice === 'custom' ? fromLocalInput(at) : quickTime(choice, now());
    const p = due ? dueProblem(due, now()) : 'too_soon';
    if (!due || p) {
      setProblem(p ?? 'too_soon');
      return;
    }
    onSubmit({ dueAt: due, note: note.trim(), userId: person === 'me' ? null : person, onlyIfNoReply });
  }

  const problemKey = dueKey(problem);
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent closeLabel={t('reminders.dialog.close')}>
        <DialogTitle>{moving ? t('reminders.dialog.moveTitle') : t('reminders.dialog.title')}</DialogTitle>
        <DialogDescription>{t('reminders.dialog.description')}</DialogDescription>
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            submit();
          }}
        >
          <fieldset className="flex flex-col gap-2">
            <legend className="mb-1 font-medium text-sm">{t('reminders.dialog.when')}</legend>
            <div className="flex flex-wrap gap-1">
              {[...QUICK_TIMES, 'custom' as const].map((q) => (
                <Button
                  key={q}
                  type="button"
                  size="sm"
                  variant={choice === q ? 'secondary' : 'outline'}
                  aria-pressed={choice === q}
                  onClick={() => {
                    setChoice(q);
                    setProblem(null);
                  }}
                >
                  {t(`reminders.dialog.quick.${q}`)}
                </Button>
              ))}
            </div>
            {choice === 'custom' ? (
              <TextField
                id="reminder-at"
                type="datetime-local"
                label={t('reminders.dialog.at')}
                value={at}
                onChange={(e) => {
                  setAt(e.target.value);
                  setProblem(null);
                }}
                error={problemKey ? t(problemKey) : undefined}
              />
            ) : problemKey ? (
              <FormError message={t(problemKey)} />
            ) : null}
          </fieldset>
          <Field>
            <FieldLabel htmlFor="reminder-note">{t('reminders.dialog.note')}</FieldLabel>
            <Textarea
              id="reminder-note"
              value={note}
              maxLength={NOTE_MAX}
              placeholder={t('reminders.dialog.notePlaceholder')}
              aria-describedby="reminder-note-hint"
              onChange={(e) => setNote(e.target.value)}
            />
            <FieldDescription id="reminder-note-hint">{t('reminders.dialog.noteHint')}</FieldDescription>
          </Field>
          {!moving && people.length > 0 ? (
            <SelectField
              id="reminder-person"
              label={t('reminders.dialog.for')}
              value={person}
              onValueChange={setPerson}
              options={[{ value: 'me', label: t('reminders.dialog.me') }, ...people]}
            />
          ) : null}
          {moving ? null : (
            <div className="flex flex-col gap-1">
              <CheckboxField
                id="reminder-only-if-no-reply"
                label={t('reminders.dialog.onlyIfNoReply')}
                checked={onlyIfNoReply}
                onCheckedChange={setOnlyIfNoReply}
              />
              <p className="pl-6 text-muted-foreground text-xs">{t('reminders.dialog.onlyIfNoReplyHint')}</p>
            </div>
          )}
          {error ? <FormError message={error} /> : null}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={() => onOpenChange(false)}>
              {t('reminders.dialog.cancel')}
            </Button>
            <Button type="submit" disabled={pending}>
              {pending ? t('reminders.dialog.saving') : t('reminders.dialog.save')}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
