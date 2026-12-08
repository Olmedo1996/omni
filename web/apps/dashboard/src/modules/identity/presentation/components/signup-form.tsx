import { Button } from '@omni/ui/components/button';
import { FieldGroup } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { PageHeader } from '@omni/ui/components/page-header';
import { TextField } from '@omni/ui/components/text-field';
import type { ReactNode } from 'react';
import type { UseFormReturn } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { type Message, useTranslateMessage } from '@/shared/i18n/message';
import { LIMITS } from '@/shared/limits';

export interface SignupValues {
  email: string;
  displayName: string;
  password: string;
}

export interface SignupFormProps {
  form: UseFormReturn<SignupValues>;
  onSubmit: (values: SignupValues) => void;
  pending: boolean;
  error?: Message;
  /** The account request was accepted: show "check your email" instead of the form. */
  sentTo?: string;
  links?: ReactNode;
}

export function SignupForm({ form, onSubmit, pending, error, sentTo, links }: SignupFormProps) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const { errors } = form.formState;
  if (sentTo !== undefined) {
    return (
      <section>
        <PageHeader title={t('identity.signup.sentTitle')} />
        <FormStatus>{t('identity.signup.sentBody', { email: sentTo })}</FormStatus>
        {links}
      </section>
    );
  }
  return (
    <section>
      <PageHeader title={t('identity.signup.title')} />
      <form noValidate onSubmit={form.handleSubmit(onSubmit)}>
        <FieldGroup>
          <TextField
            id="signup-email"
            label={t('identity.fields.email')}
            type="email"
            autoComplete="email"
            autoFocus
            error={translate(errors.email?.message)}
            {...form.register('email')}
          />
          <TextField
            id="signup-name"
            label={t('identity.fields.name')}
            autoComplete="name"
            error={translate(errors.displayName?.message)}
            {...form.register('displayName')}
          />
          <TextField
            id="signup-password"
            label={t('identity.fields.password')}
            type="password"
            autoComplete="new-password"
            hint={t('identity.fields.passwordHint', { passwordMin: LIMITS.passwordMin })}
            error={translate(errors.password?.message)}
            {...form.register('password')}
          />
          <FormError message={translate(error)} />
          <Button type="submit" disabled={pending}>
            {pending ? t('identity.signup.submitting') : t('identity.signup.submit')}
          </Button>
        </FieldGroup>
      </form>
      {links}
    </section>
  );
}
