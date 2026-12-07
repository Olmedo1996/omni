import type { FormEvent } from 'react';

import type { SetupInput } from '../../domain/member';
import { Field } from './field';

export interface SetupFormProps {
  pending: boolean;
  error?: string;
  fieldErrors: Record<string, string>;
  onSubmit: (input: Omit<SetupInput, 'timeZone'>) => void;
}

/** First admin and company of an installation (spec 0004 §4 "/setup"). */
export function SetupForm({ pending, error, fieldErrors, onSubmit }: SetupFormProps) {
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
    <form noValidate onSubmit={submit} aria-label="Configurar la instalación">
      <Field
        id="setup-code"
        name="code"
        label="Código de instalación"
        hint="Está en el log del servidor al arrancar (setup_code)."
        autoComplete="off"
        required
        error={fieldErrors.code}
      />
      <fieldset>
        <legend>Tu cuenta de administrador</legend>
        <Field
          id="setup-email"
          name="email"
          type="email"
          label="Email"
          autoComplete="username"
          required
          error={fieldErrors.email}
        />
        <Field
          id="setup-name"
          name="display_name"
          label="Tu nombre"
          autoComplete="name"
          required
          error={fieldErrors.display_name}
        />
        <Field
          id="setup-password"
          name="password"
          type="password"
          label="Contraseña"
          autoComplete="new-password"
          hint="Entre 10 y 128 caracteres."
          required
          error={fieldErrors.password}
        />
      </fieldset>
      <Field
        id="setup-tenant"
        name="tenant_name"
        label="Nombre de la empresa"
        required
        error={fieldErrors.tenant_name}
      />
      {error ? <p role="alert">{error}</p> : null}
      <button type="submit" disabled={pending}>
        {pending ? 'Configurando…' : 'Configurar'}
      </button>
    </form>
  );
}
