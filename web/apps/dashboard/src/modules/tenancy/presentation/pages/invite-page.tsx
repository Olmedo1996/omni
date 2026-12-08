import { getRouteApi, Link, useNavigate } from '@tanstack/react-router';
import { useEffect } from 'react';

import { EmailMismatchError } from '../../domain/errors';
import { InvitationLayout, InvitationSummary, NewAccountForm } from '../components/invitation-card';
import { useAcceptInvitation, useAcceptInvitationNew, useLogoutForInvitation } from '../hooks/mutations';
import { useInvitation } from '../hooks/queries';
import { errorMessage, fieldErrors } from '../view-models/messages';

const route = getRouteApi('/public/invite');

/**
 * /invite?token= (spec 0004 §4 and §9). The token is kept in the tab's storage and removed from
 * the URL; with it the page offers to accept (session with the invited email), to log in
 * (confirmed account) or to create the account.
 */
export function InvitePage() {
  const { token } = route.useSearch();
  const navigate = useNavigate();
  const invitation = useInvitation(token);
  const accept = useAcceptInvitation();
  const acceptNew = useAcceptInvitationNew();
  const logout = useLogoutForInvitation();

  // Out of the URL (history, Referer, screenshots) as soon as the query stored it.
  useEffect(() => {
    if (token && !invitation.isPending) void navigate({ to: '/invite', search: {}, replace: true });
  }, [token, invitation.isPending, navigate]);

  if (invitation.isPending) return <InvitationLayout>Cargando…</InvitationLayout>;
  if (invitation.isError)
    return (
      <InvitationLayout>
        <p role="alert">{errorMessage(invitation.error)}</p>
      </InvitationLayout>
    );

  const { preview, hasSession } = invitation.data;
  let body: React.ReactNode;
  if (hasSession) {
    body =
      accept.error instanceof EmailMismatchError ? (
        <>
          <p role="alert">Esta invitación es para {preview.email}. Cierra la sesión para aceptarla con esa cuenta.</p>
          <button
            type="button"
            disabled={logout.isPending}
            onClick={() => logout.mutate(undefined, { onSuccess: () => accept.reset() })}
          >
            Cerrar sesión
          </button>
        </>
      ) : (
        <>
          <button type="button" disabled={accept.isPending} onClick={() => accept.mutate()}>
            {accept.isPending ? 'Aceptando…' : 'Aceptar la invitación'}
          </button>
          {accept.error ? <p role="alert">{errorMessage(accept.error)}</p> : null}
        </>
      );
  } else if (preview.accountState === 'verified') {
    body = (
      <p>
        Ya tienes una cuenta con ese email.{' '}
        <Link to="/login" search={{ redirect: '/invite', email: preview.email }}>
          Inicia sesión para aceptar
        </Link>
      </p>
    );
  } else if (acceptNew.isSuccess) {
    body = (
      <p role="status">
        Cuenta creada.{' '}
        <Link to="/login" search={{ email: preview.email }}>
          Inicia sesión
        </Link>
      </p>
    );
  } else {
    body = (
      <NewAccountForm
        email={preview.email}
        pending={acceptNew.isPending}
        error={acceptNew.error ? errorMessage(acceptNew.error) : undefined}
        fieldErrors={fieldErrors(acceptNew.error)}
        onSubmit={(displayName, password) =>
          acceptNew.mutate(
            { displayName, password },
            { onSuccess: () => void navigate({ to: '/login', search: { email: preview.email } }) },
          )
        }
      />
    );
  }
  return (
    <InvitationLayout>
      <InvitationSummary preview={preview} />
      {body}
    </InvitationLayout>
  );
}
