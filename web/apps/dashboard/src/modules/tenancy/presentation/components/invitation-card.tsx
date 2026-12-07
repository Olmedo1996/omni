import type { FormEvent, ReactNode } from 'react';

import type { InvitationPreview } from '../../domain/member';
import { ROLE_LABELS } from '../view-models/messages';
import { Field } from './field';

/** Who invites to which company with which role. */
export function InvitationSummary({ preview }: { preview: InvitationPreview }) {
  return (
    <p>
      {preview.inviterName || 'Alguien'} te invita a <strong>{preview.tenantName}</strong> como{' '}
      {ROLE_LABELS[preview.role]} ({preview.email}).
    </p>
  );
}

export interface NewAccountFormProps {
  email: string;
  pending: boolean;
  error?: string;
  fieldErrors: Record<string, string>;
  onSubmit: (displayName: string, password: string) => void;
}

/** Accept by creating the account of the invited email (spec 0004 §4). */
export function NewAccountForm({ email, pending, error, fieldErrors, onSubmit }: NewAccountFormProps) {
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    onSubmit(String(f.get('display_name') ?? ''), String(f.get('password') ?? ''));
  };
  return (
    <form noValidate onSubmit={submit} aria-label="Crear cuenta y aceptar">
      <p>Crea tu cuenta para {email}:</p>
      <Field
        id="invite-name"
        name="display_name"
        label="Tu nombre"
        autoComplete="name"
        required
        error={fieldErrors.display_name}
      />
      <Field
        id="invite-password"
        name="password"
        type="password"
        label="Contraseña"
        autoComplete="new-password"
        hint="Entre 10 y 128 caracteres."
        required
        error={fieldErrors.password}
      />
      {error ? <p role="alert">{error}</p> : null}
      <button type="submit" disabled={pending}>
        {pending ? 'Aceptando…' : 'Crear cuenta y aceptar'}
      </button>
    </form>
  );
}

export function InvitationLayout({ children }: { children: ReactNode }) {
  return (
    <section>
      <h1>Invitación</h1>
      {children}
    </section>
  );
}
