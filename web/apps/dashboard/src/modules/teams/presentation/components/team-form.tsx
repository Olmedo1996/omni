import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Field, FieldDescription, FieldError, FieldLabel } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { type Message, useTranslateMessage } from '@/shared/i18n/message';

import { MAX_TEAM_DESCRIPTION, MAX_TEAM_NAME, type TeamFields } from '../../domain/team';

export interface TeamFormProps {
  /** The prefix of the field ids, so two forms can be on one page. */
  id: string;
  initial?: TeamFields;
  busy: boolean;
  error?: Message;
  fieldErrors: Record<string, string>;
  submitLabel: string;
  busyLabel: string;
  disabled?: boolean;
  onSubmit: (fields: TeamFields) => void;
}

/** Name and description of a team, for creating and for editing. */
export function TeamForm({
  id,
  initial,
  busy,
  error,
  fieldErrors,
  submitLabel,
  busyLabel,
  disabled,
  onSubmit,
}: TeamFormProps) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  // Only an existing team shows the box (spec 0027 §9); new teams hand out automatically.
  const [autoAssign, setAutoAssign] = useState(initial?.autoAssign);
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const data = new FormData(e.currentTarget);
    onSubmit({
      name: String(data.get('name') ?? ''),
      description: String(data.get('description') ?? ''),
      ...(autoAssign === undefined ? {} : { autoAssign }),
    });
  };
  const descriptionError = translate(fieldErrors.description);
  return (
    <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
      <TextField
        id={`${id}-name`}
        name="name"
        label={t('teams.form.name')}
        defaultValue={initial?.name ?? ''}
        maxLength={MAX_TEAM_NAME}
        required
        disabled={disabled}
        error={translate(fieldErrors.name)}
      />
      <Field data-invalid={descriptionError ? true : undefined}>
        <FieldLabel htmlFor={`${id}-description`}>{t('teams.form.description')}</FieldLabel>
        <Textarea
          id={`${id}-description`}
          name="description"
          defaultValue={initial?.description ?? ''}
          maxLength={MAX_TEAM_DESCRIPTION}
          disabled={disabled}
          aria-invalid={descriptionError ? true : undefined}
          aria-describedby={`${id}-description-hint`}
        />
        <FieldDescription id={`${id}-description-hint`}>{t('teams.form.descriptionHint')}</FieldDescription>
        <FieldError>{descriptionError}</FieldError>
      </Field>
      {autoAssign === undefined ? null : (
        <CheckboxField
          id={`${id}-auto-assign`}
          label={t('teams.form.autoAssign')}
          checked={autoAssign}
          disabled={disabled}
          onCheckedChange={setAutoAssign}
        />
      )}
      <FormError message={translate(error)} />
      {disabled ? null : (
        <div>
          <Button type="submit" disabled={busy}>
            {busy ? busyLabel : submitLabel}
          </Button>
        </div>
      )}
    </form>
  );
}
