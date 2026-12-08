import { getRouteApi, Link, useRouter } from '@tanstack/react-router';

import { EmailNotVerifiedError } from '../../domain/errors';
import { LoginForm } from '../components/login-form';
import { useLoginForm } from '../hooks/forms/use-login-form';
import { useResendVerification } from '../hooks/mutations/use-account-mutations';
import { useLogin } from '../hooks/mutations/use-login';
import { formErrorMessage } from '../view-models/auth-error';
import { safeRedirect } from '../view-models/redirect';

const route = getRouteApi('/public/login');

export function LoginPage() {
  const search = route.useSearch();
  const router = useRouter();
  const form = useLoginForm(search.email);
  const login = useLogin();
  const resend = useResendVerification();

  // An unconfirmed email can ask for a new link right here (spec 0003 §9).
  const resendAction =
    login.error instanceof EmailNotVerifiedError ? (
      resend.isSuccess ? (
        <p role="status">Si la cuenta necesita confirmarse, te llegará un correo nuevo.</p>
      ) : (
        <>
          <button type="button" disabled={resend.isPending} onClick={() => resend.mutate(form.getValues('email'))}>
            Reenviar el correo de confirmación
          </button>
          {resend.error ? <p>{formErrorMessage(resend.error)}</p> : null}
        </>
      )
    ) : undefined;

  return (
    <LoginForm
      form={form}
      pending={login.isPending}
      expired={search.expired === 1 && !login.error}
      error={login.error ? formErrorMessage(login.error) : undefined}
      errorAction={resendAction}
      onSubmit={(values) => {
        resend.reset();
        login.mutate(values, {
          // Only internal paths (safeRedirect): ?redirect= must not become an open redirect.
          onSuccess: () => router.history.push(safeRedirect(search.redirect)),
        });
      }}
      links={
        <p>
          <Link to="/signup">Crear una cuenta</Link> · <Link to="/forgot-password">He olvidado mi contraseña</Link>
        </p>
      }
    />
  );
}
