import type { ReactNode } from 'react';
import type { UseFormReturn } from 'react-hook-form';

import { Field } from './field';

export interface SignupValues {
  email: string;
  displayName: string;
  password: string;
}

export interface SignupFormProps {
  form: UseFormReturn<SignupValues>;
  onSubmit: (values: SignupValues) => void;
  pending: boolean;
  passwordHint: string;
  error?: string;
  /** The account request was accepted: show "revisa tu correo" instead of the form. */
  sentTo?: string;
  links?: ReactNode;
}

export function SignupForm({ form, onSubmit, pending, passwordHint, error, sentTo, links }: SignupFormProps) {
  const { errors } = form.formState;
  if (sentTo !== undefined) {
    return (
      <section>
        <h1>Revisa tu correo</h1>
        <p role="status">
          Te hemos enviado un correo a {sentTo} con un enlace para continuar. Si no llega en unos minutos, revisa la
          carpeta de spam.
        </p>
        {links}
      </section>
    );
  }
  return (
    <section>
      <h1>Crear una cuenta</h1>
      <form noValidate onSubmit={form.handleSubmit(onSubmit)}>
        <Field
          id="signup-email"
          label="Email"
          type="email"
          autoComplete="email"
          autoFocus
          error={errors.email?.message}
          {...form.register('email')}
        />
        <Field
          id="signup-name"
          label="Nombre"
          autoComplete="name"
          error={errors.displayName?.message}
          {...form.register('displayName')}
        />
        <Field
          id="signup-password"
          label="Contraseña"
          type="password"
          autoComplete="new-password"
          hint={passwordHint}
          error={errors.password?.message}
          {...form.register('password')}
        />
        {error ? <p role="alert">{error}</p> : null}
        <button type="submit" disabled={pending}>
          {pending ? 'Creando…' : 'Crear cuenta'}
        </button>
      </form>
      {links}
    </section>
  );
}
