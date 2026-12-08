import { Button } from '@omni/ui/components/button';
import { FieldGroup } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { PageHeader } from '@omni/ui/components/page-header';
import { TextField } from '@omni/ui/components/text-field';
import type { UseFormReturn } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { type Message, useTranslateMessage } from '@/shared/i18n/message';
import { LIMITS } from '@/shared/limits';

export interface ResetPasswordValues {
  password: string;
}

export interface ResetPasswordFormProps {
  form: UseFormReturn<ResetPasswordValues>;
  onSubmit: (values: ResetPasswordValues) => void;
  pending: boolean;
  error?: Message;
}

export function ResetPasswordForm({ form, onSubmit, pending, error }: ResetPasswordFormProps) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const { errors } = form.formState;
  return (
    <section>
      <PageHeader title={t('identity.reset.title')} />
      <form noValidate onSubmit={form.handleSubmit(onSubmit)}>
        <FieldGroup>
          <TextField
            id="reset-password"
            label={t('identity.fields.newPassword')}
            type="password"
            autoComplete="new-password"
            autoFocus
            hint={t('identity.fields.passwordHint', { passwordMin: LIMITS.passwordMin })}
            error={translate(errors.password?.message)}
            {...form.register('password')}
          />
          <FormError message={translate(error)} />
          <Button type="submit" disabled={pending}>
            {pending ? t('identity.reset.submitting') : t('identity.reset.submit')}
          </Button>
        </FieldGroup>
      </form>
    </section>
  );
}
