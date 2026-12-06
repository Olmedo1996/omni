import { Link } from '@tanstack/react-router';

import { EmailForm } from '../components/email-form';
import { useEmailForm } from '../hooks/forms/use-account-forms';
import { useForgotPassword } from '../hooks/mutations/use-account-mutations';
import { formErrorMessage } from '../view-models/auth-error';

export function ForgotPasswordPage() {
  const form = useEmailForm();
  const forgot = useForgotPassword();
  return (
    <section>
      <h1>Recuperar contraseña</h1>
      <EmailForm
        id="forgot"
        autoFocus
        form={form}
        pending={forgot.isPending}
        onSubmit={({ email }) => forgot.mutate(email)}
        submitLabel="Enviar enlace"
        done={
          forgot.isSuccess
            ? 'Si existe una cuenta con ese email, te llegará un correo con un enlace. Caduca en 1 hora.'
            : undefined
        }
        error={forgot.error ? formErrorMessage(forgot.error) : undefined}
      />
      <p>
        <Link to="/login">Volver a iniciar sesión</Link>
      </p>
    </section>
  );
}
