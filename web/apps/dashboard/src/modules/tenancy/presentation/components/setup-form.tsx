import { Button } from '@omni/ui/components/button';
import { FieldGroup, FieldLegend, FieldSet } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { TextField } from '@omni/ui/components/text-field';
import type { FormEvent } from 'react';
import { useTranslation } from 'react-i18next';

import { type Message, useTranslateMessage } from '@/shared/i18n/message';
import { LIMITS } from '@/shared/limits';

import type { SetupInput } from '../../domain/member';

export interface SetupFormProps {
  pending: boolean;
  error?: Message;
  /** Field name → message key. */
  fieldErrors: Record<string, string>;
  onSubmit: (input: Omit<SetupInput, 'timeZone'>) => void;
}

/** First admin and company of an installation (spec 0004 §4 "/setup"). */
export function SetupForm({ pending, error, fieldErrors, onSubmit }: SetupFormProps) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    const v = (k: string) => String(f.get(k) ?? '');
    onSubmit({
      code: v('code'),
      email: v('email'),
      displayName: v('display_name'),
      password: v('password'),
      tenantName: v('tenant_name'),
    });
  };
  return (
    <form noValidate onSubmit={submit} aria-label={t('tenancy.setup.title')}>
      <FieldGroup>
        <TextField
          id="setup-code"
          name="code"
          label={t('tenancy.setup.code')}
          hint={t('tenancy.setup.codeHint')}
          autoComplete="off"
          required
          error={translate(fieldErrors.code)}
        />
        <FieldSet>
          <FieldLegend>{t('tenancy.setup.admin')}</FieldLegend>
          <TextField
            id="setup-email"
            name="email"
            type="email"
            label={t('tenancy.fields.email')}
            autoComplete="username"
            required
            error={translate(fieldErrors.email)}
          />
          <TextField
            id="setup-name"
            name="display_name"
            label={t('tenancy.fields.yourName')}
            autoComplete="name"
            required
            error={translate(fieldErrors.display_name)}
          />
          <TextField
            id="setup-password"
            name="password"
            type="password"
            label={t('tenancy.fields.password')}
            autoComplete="new-password"
            hint={t('tenancy.fields.passwordRange', LIMITS)}
            required
            error={translate(fieldErrors.password)}
          />
        </FieldSet>
        <TextField
          id="setup-tenant"
          name="tenant_name"
          label={t('tenancy.fields.companyName')}
          required
          error={translate(fieldErrors.tenant_name)}
        />
        <FormError message={translate(error)} />
        <Button type="submit" disabled={pending}>
          {pending ? t('tenancy.setup.submitting') : t('tenancy.setup.submit')}
        </Button>
      </FieldGroup>
    </form>
  );
}
