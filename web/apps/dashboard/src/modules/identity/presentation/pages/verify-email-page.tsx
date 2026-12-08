import { getRouteApi, Link } from '@tanstack/react-router';
import { useCallback } from 'react';

import { InvalidTokenError } from '../../domain/errors';
import { EmailForm } from '../components/email-form';
import { useEmailForm } from '../hooks/forms/use-account-forms';
import { useResendVerification, useVerifyEmail } from '../hooks/mutations/use-account-mutations';
import { useTokenFromUrl } from '../hooks/use-token-from-url';
import { formErrorMessage } from '../view-models/auth-error';

const route = getRouteApi('/public/verify-email');

function ResendForm() {
  const form = useEmailForm();
  const resend = useResendVerification();
  return (
    <EmailForm
      id="resend"
      form={form}
      pending={resend.isPending}
      onSubmit={({ email }) => resend.mutate(email)}
      submitLabel="Enviar un enlace nuevo"
      done={resend.isSuccess ? 'Si la cuenta necesita confirmarse, te llegará un correo nuevo.' : undefined}
      error={resend.error ? formErrorMessage(resend.error) : undefined}
    >
      <p>Escribe tu email y te enviaremos un enlace nuevo.</p>
    </EmailForm>
  );
}

/** Confirms on open (the link from the email), then removes the token from the URL. */
export function VerifyEmailPage() {
  const verify = useVerifyEmail();
  const { mutate } = verify;
  const token = useTokenFromUrl(
    route.useSearch().token,
    useCallback((t: string) => mutate(t), [mutate]),
  );

  if (verify.isSuccess) {
    return (
      <section>
        <h1>Email confirmado</h1>
        <p role="status">Ya puedes iniciar sesión.</p>
        <Link to="/login">Iniciar sesión</Link>
      </section>
    );
  }
  if (!token || verify.error instanceof InvalidTokenError) {
    return (
      <section>
        <h1>Enlace no válido</h1>
        <p role="alert">{formErrorMessage(new InvalidTokenError())}</p>
        <ResendForm />
      </section>
    );
  }
  if (verify.error) {
    return (
      <section>
        <h1>Confirmar email</h1>
        <p role="alert">{formErrorMessage(verify.error)}</p>
        <button type="button" onClick={() => mutate(token)}>
          Reintentar
        </button>
      </section>
    );
  }
  return (
    <section>
      <h1>Confirmar email</h1>
      <p role="status">Confirmando…</p>
    </section>
  );
}
