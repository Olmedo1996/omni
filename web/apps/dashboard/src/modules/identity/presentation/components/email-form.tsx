import type { ReactNode } from 'react';
import type { UseFormReturn } from 'react-hook-form';

import { Field } from './field';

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
  error?: string;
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
  const { errors } = form.formState;
  return (
    <form noValidate onSubmit={form.handleSubmit(onSubmit)}>
      {children}
      <Field
        id={`${id}-email`}
        label="Email"
        type="email"
        autoComplete="email"
        autoFocus={autoFocus}
        error={errors.email?.message}
        {...form.register('email')}
      />
      {done ? <p role="status">{done}</p> : null}
      {error ? <p role="alert">{error}</p> : null}
      <button type="submit" disabled={pending}>
        {submitLabel}
      </button>
    </form>
  );
}
