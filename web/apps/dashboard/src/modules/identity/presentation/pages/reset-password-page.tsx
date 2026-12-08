import { getRouteApi, Link } from '@tanstack/react-router';

import { InvalidTokenError, ValidationError } from '../../domain/errors';
import { ResetPasswordForm } from '../components/reset-password-form';
import { PASSWORD_HINT } from '../hooks/forms/schemas';
import { useResetPasswordForm } from '../hooks/forms/use-account-forms';
import { useResetPassword } from '../hooks/mutations/use-account-mutations';
import { useTokenFromUrl } from '../hooks/use-token-from-url';
import { formErrorMessage, toFieldMessages } from '../view-models/auth-error';

const route = getRouteApi('/public/reset-password');

function InvalidLink() {
  return (
    <section>
      <h1>Enlace no válido</h1>
      <p role="alert">{formErrorMessage(new InvalidTokenError())}</p>
      <Link to="/forgot-password">Pedir un enlace nuevo</Link>
    </section>
  );
}

/** Keeps the token in memory (removed from the URL on open) and sends it with the new password. */
export function ResetPasswordPage() {
  const token = useTokenFromUrl(route.useSearch().token);
  const form = useResetPasswordForm();
  const reset = useResetPassword();

  if (!token || reset.error instanceof InvalidTokenError) return <InvalidLink />;
  if (reset.isSuccess) {
    return (
      <section>
        <h1>Contraseña cambiada</h1>
        <p role="status">Hemos cerrado todas tus sesiones. Inicia sesión con la contraseña nueva.</p>
        <Link to="/login">Iniciar sesión</Link>
      </section>
    );
  }
  const err = reset.error;
  return (
    <ResetPasswordForm
      form={form}
      pending={reset.isPending}
      passwordHint={PASSWORD_HINT}
      onSubmit={({ password }) =>
        reset.mutate(
          { token, password },
          {
            onError: (e) => {
              const { password: message } = toFieldMessages(e, { password: 'password' } as const);
              if (message) form.setError('password', { message });
            },
          },
        )
      }
      error={err && !(err instanceof ValidationError) ? formErrorMessage(err) : undefined}
    />
  );
}
