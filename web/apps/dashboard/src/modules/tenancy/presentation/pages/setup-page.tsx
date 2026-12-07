import { Link, useNavigate } from '@tanstack/react-router';

import { SetupDoneError } from '../../domain/errors';
import { SetupForm } from '../components/setup-form';
import { useRunSetup } from '../hooks/mutations';
import { useSetupStatus } from '../hooks/queries';
import { errorMessage, fieldErrors } from '../view-models/messages';

/** /setup: only while no company exists; at the end, to the login. */
export function SetupPage() {
  const status = useSetupStatus();
  const setup = useRunSetup();
  const navigate = useNavigate();

  let body: React.ReactNode;
  if (status.isPending) body = <p>Cargando…</p>;
  else if (status.isError) body = <p role="alert">{errorMessage(status.error)}</p>;
  else if (!status.data.available || setup.error instanceof SetupDoneError)
    body = (
      <p role="status">
        Esta instalación ya está configurada. <Link to="/login">Inicia sesión</Link>
      </p>
    );
  else
    body = (
      <SetupForm
        pending={setup.isPending}
        error={setup.error ? errorMessage(setup.error) : undefined}
        fieldErrors={fieldErrors(setup.error)}
        onSubmit={(input) =>
          setup.mutate(
            { ...input, timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone },
            { onSuccess: () => void navigate({ to: '/login', search: { email: input.email.trim() } }) },
          )
        }
      />
    );
  return (
    <section>
      <h1>Configurar la instalación</h1>
      {body}
    </section>
  );
}
