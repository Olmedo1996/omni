import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Field, FieldLabel } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { type AutoReplies, type Day, type DayMode, defaultWeek, LIMITS } from '../../domain/automation';

const DAY_KEYS = [0, 1, 2, 3, 4, 5, 6] as const;

/** Business hours, greeting and out-of-office message of an inbox (spec 0031 §5.7). */
export function AutoRepliesForm({
  initial,
  busy,
  error,
  notice,
  onSubmit,
}: {
  initial: AutoReplies;
  busy: boolean;
  error?: string;
  notice?: string;
  onSubmit: (value: AutoReplies) => void;
}) {
  const { t } = useTranslation();
  const days = t('automations.replies.days', { returnObjects: true }) as readonly string[];
  const [timeZone, setTimeZone] = useState(initial.timeZone);
  const [hours, setHours] = useState<Day[]>(initial.hours.length === 7 ? initial.hours : defaultWeek());
  const [always, setAlways] = useState(initial.hours.length === 0);
  const [greeting, setGreeting] = useState(initial.greeting);
  const [outOfOffice, setOutOfOffice] = useState(initial.outOfOffice);

  const setDay = (i: number, d: Partial<Day>) => setHours((all) => all.map((x, j) => (j === i ? { ...x, ...d } : x)));
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    onSubmit({ timeZone, hours: always ? [] : hours, greeting, outOfOffice, version: initial.version });
  };

  return (
    <form onSubmit={submit} className="flex max-w-2xl flex-col gap-4" noValidate>
      <p className="text-sm text-muted-foreground">{t('automations.replies.description')}</p>
      <TextField
        id="auto-tz"
        label={t('automations.replies.timeZone')}
        value={timeZone}
        maxLength={64}
        hint={t('automations.replies.timeZoneHint')}
        onChange={(e) => setTimeZone(e.target.value)}
      />
      <CheckboxField
        id="auto-always"
        label={t('automations.replies.alwaysOpen')}
        checked={always}
        onCheckedChange={setAlways}
      />
      {always ? null : (
        <ul className="flex flex-col gap-2">
          {DAY_KEYS.map((i) => {
            const d = hours[i] as Day;
            return (
              <li key={i} className="grid items-end gap-2 sm:grid-cols-[8rem_1fr_7rem_7rem]">
                <span className="pb-2 text-sm font-medium">{days[i]}</span>
                <SelectField
                  id={`auto-day-${i}`}
                  label={t('automations.replies.modes.range')}
                  value={d.mode}
                  onValueChange={(v) => {
                    const mode = v as DayMode;
                    setDay(
                      i,
                      mode === 'range' ? { mode, opens: d.opens || '09:00', closes: d.closes || '18:00' } : { mode },
                    );
                  }}
                  options={(['closed', 'all_day', 'range'] as const).map((m) => ({
                    value: m,
                    label: t(`automations.replies.modes.${m}`),
                  }))}
                />
                {d.mode === 'range' ? (
                  <>
                    <Field>
                      <FieldLabel htmlFor={`auto-opens-${i}`}>{t('automations.replies.opens')}</FieldLabel>
                      <Input
                        id={`auto-opens-${i}`}
                        type="time"
                        value={d.opens}
                        onChange={(e) => setDay(i, { opens: e.target.value })}
                      />
                    </Field>
                    <Field>
                      <FieldLabel htmlFor={`auto-closes-${i}`}>{t('automations.replies.closes')}</FieldLabel>
                      <Input
                        id={`auto-closes-${i}`}
                        type="time"
                        value={d.closes}
                        onChange={(e) => setDay(i, { closes: e.target.value })}
                      />
                    </Field>
                  </>
                ) : null}
              </li>
            );
          })}
        </ul>
      )}
      <Field>
        <FieldLabel htmlFor="auto-greeting">{t('automations.replies.greeting')}</FieldLabel>
        <Textarea
          id="auto-greeting"
          rows={3}
          maxLength={LIMITS.reply}
          value={greeting}
          aria-describedby="auto-empty-hint"
          onChange={(e) => setGreeting(e.target.value)}
        />
      </Field>
      <Field>
        <FieldLabel htmlFor="auto-ooo">{t('automations.replies.outOfOffice')}</FieldLabel>
        <Textarea
          id="auto-ooo"
          rows={3}
          maxLength={LIMITS.reply}
          value={outOfOffice}
          aria-describedby="auto-empty-hint"
          onChange={(e) => setOutOfOffice(e.target.value)}
        />
      </Field>
      <span id="auto-empty-hint" className="text-xs text-muted-foreground">
        {t('automations.replies.emptyHint')}
      </span>
      {error ? <FormError message={error} /> : null}
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      <Button type="submit" className="self-start" disabled={busy}>
        {busy ? t('automations.saving') : t('automations.save')}
      </Button>
    </form>
  );
}
