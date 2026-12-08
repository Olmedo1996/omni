import { Button } from '@omni/ui/components/button';
import { FieldGroup } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { TextField } from '@omni/ui/components/text-field';
import type { FormEvent } from 'react';
import { useTranslation } from 'react-i18next';

import { type Message, useTranslateMessage } from '@/shared/i18n/message';
import { LIMITS } from '@/shared/limits';

export interface CreateTenantFormProps {
  pending: boolean;
  error?: Message;
  /** Field name → message key. */
  fieldErrors: Record<string, string>;
  onSubmit: (name: string) => void;
}

export function CreateTenantForm({ pending, error, fieldErrors, onSubmit }: CreateTenantFormProps) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    onSubmit(String(new FormData(e.currentTarget).get('name') ?? ''));
  };
  return (
    <form noValidate onSubmit={submit} aria-label={t('tenancy.welcome.create')}>
      <FieldGroup>
        <TextField
          id="tenant-name"
          name="name"
          label={t('tenancy.fields.companyName')}
          required
          maxLength={LIMITS.nameMax}
          error={translate(fieldErrors.name)}
        />
        <FormError message={translate(error)} />
        <Button type="submit" disabled={pending}>
          {pending ? t('tenancy.welcome.creating') : t('tenancy.welcome.create')}
        </Button>
      </FieldGroup>
    </form>
  );
}
