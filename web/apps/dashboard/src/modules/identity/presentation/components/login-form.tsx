import type { ReactNode } from 'react';
import type { UseFormReturn } from 'react-hook-form';

import { Field } from './field';

export interface LoginValues {
  email: string;
  password: string;
}

export interface LoginFormProps {
  form: UseFormReturn<LoginValues>;
  onSubmit: (values: LoginValues) => void;
  pending: boolean;
  /** Error not tied to a field (wrong credentials, too many attempts, offline). */
  error?: string;
  /** The session ended in the middle of use (?expired=1). */
  expired: boolean;
  /** Extra content under the error, e.g. the "resend" action of an unconfirmed email. */
  errorAction?: ReactNode;
  links?: ReactNode;
}

export function LoginForm({ form, onSubmit, pending, error, expired, errorAction, links }: LoginFormProps) {
  const { errors } = form.formState;
  return (
    <section>
      <h1>Iniciar sesión</h1>
      {expired ? <p role="status">Tu sesión terminó. Vuelve a iniciar sesión.</p> : null}
      <form noValidate onSubmit={form.handleSubmit(onSubmit)}>
        <Field
          id="login-email"
          label="Email"
          type="email"
          autoComplete="username"
          autoFocus
          error={errors.email?.message}
          {...form.register('email')}
        />
        <Field
          id="login-password"
          label="Contraseña"
          type="password"
          autoComplete="current-password"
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
          {pending ? 'Entrando…' : 'Entrar'}
        </button>
      </form>
      {links}
    </section>
  );
}
