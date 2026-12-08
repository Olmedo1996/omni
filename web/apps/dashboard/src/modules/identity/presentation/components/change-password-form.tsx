import { Button } from '@omni/ui/components/button';
import { FieldGroup } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { SectionCard } from '@omni/ui/components/section-card';
import { TextField } from '@omni/ui/components/text-field';
import type { UseFormReturn } from 'react-hook-form';
import { useTranslation } from 'react-i18next';

import { useTranslateMessage } from '@/shared/i18n/message';
import { LIMITS } from '@/shared/limits';

export interface ChangePasswordValues {
  current: string;
  next: string;
}

export interface ChangePasswordFormProps {
  form: UseFormReturn<ChangePasswordValues>;
  onSubmit: (values: ChangePasswordValues) => void;
  pending: boolean;
  done: boolean;
  error?: string;
}

export function ChangePasswordForm({ form, onSubmit, pending, done, error }: ChangePasswordFormProps) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const { errors } = form.formState;
  return (
    <SectionCard title={t('identity.password.title')}>
      <form noValidate onSubmit={form.handleSubmit(onSubmit)}>
        <FieldGroup>
          <TextField
            id="password-current"
            label={t('identity.password.current')}
            type="password"
            autoComplete="current-password"
            error={translate(errors.current?.message)}
            {...form.register('current')}
          />
          <TextField
            id="password-next"
            label={t('identity.fields.newPassword')}
            type="password"
            autoComplete="new-password"
            hint={t('identity.fields.passwordHint', { passwordMin: LIMITS.passwordMin })}
            error={translate(errors.next?.message)}
            {...form.register('next')}
          />
          {done ? <FormStatus>{t('identity.password.done')}</FormStatus> : null}
          <FormError message={error} />
          <Button type="submit" disabled={pending}>
            {pending ? t('identity.password.changing') : t('identity.password.submit')}
          </Button>
        </FieldGroup>
      </form>
    </SectionCard>
  );
}
