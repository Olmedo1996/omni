import { Button } from '@omni/ui/components/button';
import { FieldGroup } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { PageHeader } from '@omni/ui/components/page-header';
import { TextField } from '@omni/ui/components/text-field';
import type { ReactNode } from 'react';
import type { UseFormReturn } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { type Message, useTranslateMessage } from '@/shared/i18n/message';

export interface LoginValues {
  email: string;
  password: string;
}

export interface LoginFormProps {
  form: UseFormReturn<LoginValues>;
  onSubmit: (values: LoginValues) => void;
  pending: boolean;
  /** Error not tied to a field (wrong credentials, too many attempts, offline). */
  error?: Message;
  /** The session ended in the middle of use (?expired=1). */
  expired: boolean;
  /** Extra content under the error, e.g. the "resend" action of an unconfirmed email. */
  errorAction?: ReactNode;
  links?: ReactNode;
}

export function LoginForm({ form, onSubmit, pending, error, expired, errorAction, links }: LoginFormProps) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const { errors } = form.formState;
  return (
    <section>
      <PageHeader title={t('identity.login.title')} />
      <form noValidate onSubmit={form.handleSubmit(onSubmit)}>
        <FieldGroup>
          {expired ? <FormStatus>{t('common.errors.sessionEnded')}</FormStatus> : null}
          <TextField
            id="login-email"
            label={t('identity.fields.email')}
            type="email"
            autoComplete="username"
            autoFocus
            error={translate(errors.email?.message)}
            {...form.register('email')}
          />
          <TextField
            id="login-password"
            label={t('identity.fields.password')}
            type="password"
            autoComplete="current-password"
            error={translate(errors.password?.message)}
            {...form.register('password')}
          />
          <FormError message={translate(error)}>{errorAction}</FormError>
          <Button type="submit" disabled={pending}>
            {pending ? t('identity.login.submitting') : t('identity.login.submit')}
          </Button>
        </FieldGroup>
      </form>
      {links}
    </section>
  );
}
