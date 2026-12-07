import { TenantCreationDisabledError } from '../../domain/errors';
import { CreateTenantForm } from '../components/create-tenant-form';
import { useCreateTenant } from '../hooks/mutations';
import { errorMessage, fieldErrors } from '../view-models/messages';

/** Without companies (spec 0004 §9): create one, or wait for an invitation. */
export function WelcomePage() {
  const create = useCreateTenant();
  // There is no way to know beforehand: once the backend says it is off, only the text stays.
  const disabled = create.error instanceof TenantCreationDisabledError;
  return (
    <section>
      <h1>Bienvenido/a</h1>
      <p>
        Todavía no perteneces a ninguna empresa. Si te invitaron, revisa tu correo y abre el enlace de la invitación.
      </p>
      {disabled ? (
        <p role="status">En esta instalación no se pueden crear empresas: pide a un administrador que te invite.</p>
      ) : (
        <>
          <h2>Crea tu empresa</h2>
          <CreateTenantForm
            pending={create.isPending}
            error={create.error ? errorMessage(create.error) : undefined}
            fieldErrors={fieldErrors(create.error)}
            onSubmit={(name) => create.mutate({ name, timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone })}
          />
        </>
      )}
    </section>
  );
}
