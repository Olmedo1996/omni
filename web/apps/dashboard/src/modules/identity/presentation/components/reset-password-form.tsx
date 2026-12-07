import type { ReactNode } from 'react';
import type { UseFormReturn } from 'react-hook-form';

import { Field } from './field';

export interface ResetPasswordValues {
  password: string;
}

export interface ResetPasswordFormProps {
  form: UseFormReturn<ResetPasswordValues>;
  onSubmit: (values: ResetPasswordValues) => void;
  pending: boolean;
  passwordHint: string;
  error?: string;
  /** Shown under the error, e.g. a link to ask for a new link. */
  errorAction?: ReactNode;
}

export function ResetPasswordForm({
  form,
  onSubmit,
  pending,
  passwordHint,
  error,
  errorAction,
}: ResetPasswordFormProps) {
  const { errors } = form.formState;
  return (
    <section>
      <h1>Nueva contraseña</h1>
      <form noValidate onSubmit={form.handleSubmit(onSubmit)}>
        <Field
          id="reset-password"
          label="Contraseña nueva"
          type="password"
          autoComplete="new-password"
          autoFocus
          hint={passwordHint}
          error={errors.password?.message}
          {...form.register('password')}
        />
        {error ? (
          <div role="alert">
            <p>{error}</p>
            {errorAction}
          </div>
        ) : null}
        <button type="submit" disabled={pending}>
          {pending ? 'Guardando…' : 'Guardar contraseña'}
        </button>
      </form>
    </section>
  );
}
