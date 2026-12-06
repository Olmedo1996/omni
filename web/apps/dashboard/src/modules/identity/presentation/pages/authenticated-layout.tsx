import { Link, Outlet, useNavigate } from '@tanstack/react-router';

import { useLogout } from '../hooks/mutations/use-logout';
import { formErrorMessage } from '../view-models/auth-error';

/** Layout of every page behind the guard: navigation and "cerrar sesión". */
export function AuthenticatedLayout() {
  const logout = useLogout();
  const navigate = useNavigate();
  return (
    <>
      <header>
        <nav aria-label="Principal">
          <Link to="/">Inicio</Link> · <Link to="/settings/profile">Perfil</Link>
        </nav>
        <button
          type="button"
          disabled={logout.isPending}
          onClick={() => logout.mutate(undefined, { onSuccess: () => void navigate({ to: '/login' }) })}
        >
          Cerrar sesión
        </button>
        {logout.error ? <p role="alert">{formErrorMessage(logout.error)}</p> : null}
      </header>
      <Outlet />
    </>
  );
}
