import { Button } from '@omni/ui/components/button';
import { FieldGroup } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { TextField } from '@omni/ui/components/text-field';
import type { ReactNode } from 'react';
import type { UseFormReturn } from 'react-hook-form';
import { useTranslation } from 'react-i18next';
import { type Message, useTranslateMessage } from '@/shared/i18n/message';

export interface EmailValues {
  email: string;
}

export interface EmailFormProps {
  id: string;
  form: UseFormReturn<EmailValues>;
  onSubmit: (values: EmailValues) => void;
  pending: boolean;
  submitLabel: string;
  /** Shown after a successful send. The text is the same for any email (no enumeration). */
  done?: string;
  error?: Message;
  autoFocus?: boolean;
  children?: ReactNode;
}

/** One email field and a button: "olvidé mi contraseña" and "reenviar confirmación". */
export function EmailForm({
  id,
  form,
  onSubmit,
  pending,
  submitLabel,
  done,
  error,
  autoFocus,
  children,
}: EmailFormProps) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const { errors } = form.formState;
  return (
    <form noValidate onSubmit={form.handleSubmit(onSubmit)}>
      <FieldGroup>
        {children}
        <TextField
          id={`${id}-email`}
          label={t('identity.fields.email')}
          type="email"
          autoComplete="email"
          autoFocus={autoFocus}
          error={translate(errors.email?.message)}
          {...form.register('email')}
        />
        {done ? <FormStatus>{done}</FormStatus> : null}
        <FormError message={translate(error)} />
        <Button type="submit" disabled={pending}>
          {submitLabel}
        </Button>
      </FieldGroup>
    </form>
  );
}
