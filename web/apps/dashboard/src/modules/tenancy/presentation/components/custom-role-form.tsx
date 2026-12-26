import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Field, FieldDescription, FieldError, FieldLabel } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { type Message, useTranslateMessage } from '@/shared/i18n/message';

import {
  type ConversationScope,
  type CustomRoleInput,
  type GrantablePermission,
  isScope,
  SCOPES,
} from '../../domain/custom-role';

export const MAX_ROLE_NAME = 40;
export const MAX_ROLE_DESCRIPTION = 200;

export interface CustomRoleFormProps {
  /** The prefix of the field ids, so two forms can be on one page. */
  id: string;
  initial?: CustomRoleInput;
  /** What a role may add, in the order to show it. */
  grantable: readonly GrantablePermission[];
  busy: boolean;
  error?: Message;
  fieldErrors: Record<string, string>;
  submitLabel: string;
  busyLabel: string;
  onSubmit: (input: CustomRoleInput) => void;
}

/** Name, description and the permissions a custom role adds to the agent (spec 0056 §9). */
export function CustomRoleForm({
  id,
  initial,
  grantable,
  busy,
  error,
  fieldErrors,
  submitLabel,
  busyLabel,
  onSubmit,
}: CustomRoleFormProps) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const [permissions, setPermissions] = useState<GrantablePermission[]>(initial?.permissions ?? []);
  const [scope, setScope] = useState<ConversationScope>(initial?.scope ?? 'all');
  const toggle = (p: GrantablePermission, on: boolean) =>
    setPermissions((cur) => (on ? [...cur.filter((x) => x !== p), p] : cur.filter((x) => x !== p)));
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const data = new FormData(e.currentTarget);
    onSubmit({
      name: String(data.get('name') ?? '').trim(),
      description: String(data.get('description') ?? '').trim(),
      scope,
      // In the order the screen shows them, whatever order they were ticked in.
      permissions: grantable.filter((p) => permissions.includes(p)),
    });
  };
  const descriptionError = translate(fieldErrors.description);
  const permissionsError = translate(fieldErrors.permissions);
  return (
    <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
      <TextField
        id={`${id}-name`}
        name="name"
        label={t('roles.form.name')}
        defaultValue={initial?.name ?? ''}
        maxLength={MAX_ROLE_NAME}
        required
        error={translate(fieldErrors.name)}
      />
      <Field data-invalid={descriptionError ? true : undefined}>
        <FieldLabel htmlFor={`${id}-description`}>{t('roles.form.description')}</FieldLabel>
        <Textarea
          id={`${id}-description`}
          name="description"
          defaultValue={initial?.description ?? ''}
          maxLength={MAX_ROLE_DESCRIPTION}
          aria-invalid={descriptionError ? true : undefined}
          aria-describedby={`${id}-description-hint`}
        />
        <FieldDescription id={`${id}-description-hint`}>{t('roles.form.descriptionHint')}</FieldDescription>
        <FieldError>{descriptionError}</FieldError>
      </Field>
      <SelectField
        id={`${id}-scope`}
        label={t('roles.form.scope')}
        options={SCOPES.map((s) => ({ value: s, label: t(`roles.scopes.${s}`) }))}
        value={scope}
        onValueChange={(v) => {
          if (isScope(v)) setScope(v);
        }}
      />
      <fieldset className="flex flex-col gap-2">
        <legend className="mb-2 text-sm font-medium">{t('roles.form.permissions')}</legend>
        {grantable.map((p) => (
          <CheckboxField
            key={p}
            id={`${id}-perm-${p}`}
            label={t(`roles.permissions.${p}`)}
            checked={permissions.includes(p)}
            onCheckedChange={(on) => toggle(p, on)}
          />
        ))}
        {permissionsError ? <p className="text-sm text-destructive">{permissionsError}</p> : null}
      </fieldset>
      <FormError message={translate(error)} />
      <div>
        <Button type="submit" disabled={busy}>
          {busy ? busyLabel : submitLabel}
        </Button>
      </div>
    </form>
  );
}
