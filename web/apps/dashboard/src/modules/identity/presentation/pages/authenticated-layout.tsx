import { Link, Outlet, useNavigate } from '@tanstack/react-router';
import type { ComponentType } from 'react';

import { useTranslateMessage } from '@/shared/i18n/message';

import { useLogout } from '../hooks/mutations/use-logout';
import { formErrorMessage } from '../view-models/auth-error';

export interface AuthenticatedLayoutProps {
  /** Filled by app/ (the company switcher of tenancy); identity does not know what it is. */
  headerSlot?: ComponentType;
}

/** Layout of every page behind the guard: navigation and "cerrar sesión". */
export function AuthenticatedLayout({ headerSlot: HeaderSlot }: AuthenticatedLayoutProps) {
  const translate = useTranslateMessage();
  const logout = useLogout();
  const navigate = useNavigate();
  return (
    <>
      <header>
        {HeaderSlot ? <HeaderSlot /> : null}
        <nav aria-label="Principal">
          <Link to="/">Inicio</Link> · <Link to="/settings/profile">Perfil</Link> ·{' '}
          <Link to="/settings/general">Empresa</Link> · <Link to="/settings/members">Miembros</Link>
        </nav>
        <button
          type="button"
          disabled={logout.isPending}
          onClick={() => logout.mutate(undefined, { onSuccess: () => void navigate({ to: '/login' }) })}
        >
          Cerrar sesión
        </button>
        {logout.error ? <p role="alert">{translate(formErrorMessage(logout.error))}</p> : null}
      </header>
      <main>
        <Outlet />
      </main>
    </>
  );
}
