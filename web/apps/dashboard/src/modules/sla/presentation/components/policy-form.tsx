import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Field, FieldDescription, FieldError, FieldLabel } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import {
  checkPolicy,
  fromUnits,
  MAX_DESCRIPTION,
  MAX_NAME,
  type PolicyFields,
  type Targets,
  toUnits,
  type Unit,
} from '../../domain/sla';
import { TARGET_FIELDS } from '../view-models/format';

type Draft = Record<keyof Targets, { value: string; unit: Unit }>;

function draftOf(targets: Targets | undefined): Draft {
  const one = (s: number | null | undefined) => {
    if (s === null || s === undefined) return { value: '', unit: 'minutes' as Unit };
    const u = toUnits(s);
    return { value: String(u.value), unit: u.unit };
  };
  return {
    firstResponse: one(targets?.firstResponse),
    nextResponse: one(targets?.nextResponse),
    resolution: one(targets?.resolution),
  };
}

/**
 * Name, description, the three targets in minutes or hours and the business-hours switch
 * (spec 0034 §9). Props only: the page saves and passes the server's messages back.
 */
export function PolicyForm({
  initial,
  busy,
  error,
  serverErrors,
  onSubmit,
  onCancel,
}: {
  initial?: PolicyFields;
  busy: boolean;
  error?: string;
  /** Field → message, already translated. */
  serverErrors: Record<string, string>;
  onSubmit: (fields: PolicyFields) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const [draft, setDraft] = useState<Draft>(() => draftOf(initial?.targets));
  const [hours, setHours] = useState(initial?.businessHours ?? false);
  const [local, setLocal] = useState<Record<string, string>>({});
  const errors = { ...serverErrors, ...local };

  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const data = new FormData(e.currentTarget);
    const targets: Targets = {
      firstResponse: fromUnits(draft.firstResponse.value, draft.firstResponse.unit),
      nextResponse: fromUnits(draft.nextResponse.value, draft.nextResponse.unit),
      resolution: fromUnits(draft.resolution.value, draft.resolution.unit),
    };
    const fields: PolicyFields = {
      name: String(data.get('name') ?? ''),
      description: String(data.get('description') ?? ''),
      targets,
      businessHours: hours,
    };
    // A value typed but not a positive number is invalid, not "no target".
    const problems: Record<string, string> = {};
    for (const f of TARGET_FIELDS) {
      if (draft[f.key].value.trim() !== '' && targets[f.key] === null)
        problems[f.field] = t('sla.fields.targetInvalid');
    }
    for (const [field, p] of Object.entries(checkPolicy(fields))) {
      problems[field] ??=
        field === 'targets'
          ? t('sla.fields.targetsRequired')
          : field.endsWith('_seconds')
            ? t('sla.fields.targetInvalid')
            : p === 'required'
              ? t('common.fieldErrors.required')
              : t('common.fieldErrors.too_long');
    }
    setLocal(problems);
    if (Object.keys(problems).length === 0) onSubmit(fields);
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
      <TextField
        id="sla-name"
        name="name"
        label={t('sla.fields.name')}
        defaultValue={initial?.name ?? ''}
        maxLength={MAX_NAME}
        required
        error={errors.name}
      />
      <Field data-invalid={errors.description ? true : undefined}>
        <FieldLabel htmlFor="sla-description">{t('sla.fields.description')}</FieldLabel>
        <Textarea
          id="sla-description"
          name="description"
          rows={2}
          defaultValue={initial?.description ?? ''}
          maxLength={MAX_DESCRIPTION}
          aria-invalid={errors.description ? true : undefined}
        />
        {errors.description ? <FieldError>{errors.description}</FieldError> : null}
      </Field>
      <fieldset className="m-0 flex flex-col gap-3 border-0 p-0" aria-describedby="sla-targets-hint">
        <FieldDescription id="sla-targets-hint">{t('sla.fields.targetsHint')}</FieldDescription>
        {TARGET_FIELDS.map((f) => {
          const label = t(`sla.targets.${f.kind}`);
          const err = errors[f.field];
          return (
            <Field key={f.kind} data-invalid={err ? true : undefined}>
              <FieldLabel htmlFor={`sla-${f.kind}`}>{label}</FieldLabel>
              <div className="flex gap-2">
                <Input
                  id={`sla-${f.kind}`}
                  inputMode="decimal"
                  className="max-w-32"
                  value={draft[f.key].value}
                  aria-invalid={err ? true : undefined}
                  onChange={(e) => setDraft({ ...draft, [f.key]: { ...draft[f.key], value: e.target.value } })}
                />
                <select
                  aria-label={t('sla.fields.unit', { target: label })}
                  className="h-9 rounded-md border bg-background px-2 text-sm"
                  value={draft[f.key].unit}
                  onChange={(e) => setDraft({ ...draft, [f.key]: { ...draft[f.key], unit: e.target.value as Unit } })}
                >
                  <option value="minutes">{t('sla.units.minutes')}</option>
                  <option value="hours">{t('sla.units.hours')}</option>
                </select>
              </div>
              {err ? <FieldError>{err}</FieldError> : null}
            </Field>
          );
        })}
        {errors.targets ? <FieldError>{errors.targets}</FieldError> : null}
      </fieldset>
      <div className="flex flex-col gap-1">
        <CheckboxField
          id="sla-business-hours"
          label={t('sla.fields.businessHours')}
          checked={hours}
          onCheckedChange={setHours}
        />
        <p className="text-xs text-muted-foreground">{t('sla.fields.businessHoursHint')}</p>
      </div>
      {initial ? <p className="text-xs text-muted-foreground">{t('sla.fields.editHint')}</p> : null}
      {error ? <FormError message={error} /> : null}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onCancel}>
          {t('sla.cancel')}
        </Button>
        <Button type="submit" disabled={busy}>
          {t('sla.save')}
        </Button>
      </div>
    </form>
  );
}
