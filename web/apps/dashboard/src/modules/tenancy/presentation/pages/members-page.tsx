import { useState } from 'react';

import { useTranslateMessage } from '@/shared/i18n/message';

import { can } from '../../domain/role';
import { InvitationsSection } from '../components/invitations-section';
import { MembersList } from '../components/members-list';
import {
  useChangeRole,
  useInvite,
  useLeaveTenant,
  useRemoveMember,
  useResendInvitation,
  useRevokeInvitation,
} from '../hooks/mutations';
import { useActiveTenant, useInvitations, useMembers } from '../hooks/queries';
import { errorMessage, fieldErrors } from '../view-models/messages';

/** /settings/members (spec 0004 §9): members and, for admins, invitations. */
export function MembersPage() {
  const translate = useTranslateMessage();
  const active = useActiveTenant();
  const role = active.data?.role ?? 'agent';
  const canManage = can(role, 'members.manage');
  const members = useMembers();
  const invitations = useInvitations(can(role, 'invitations.manage'));
  const changeRole = useChangeRole();
  const remove = useRemoveMember();
  const leave = useLeaveTenant();
  const invite = useInvite();
  const resend = useResendInvitation();
  const revoke = useRevokeInvitation();
  const [confirmLeave, setConfirmLeave] = useState(false);
  const [inviteKey, setInviteKey] = useState(0);

  const memberError = changeRole.error ?? remove.error;
  const invitationError = resend.error ?? revoke.error;
  return (
    <section>
      <h1>Miembros</h1>
      {members.data ? (
        <MembersList
          members={members.data}
          canManage={canManage}
          busyId={changeRole.isPending ? changeRole.variables?.userId : remove.isPending ? remove.variables : undefined}
          onChangeRole={(userId, r) => {
            remove.reset();
            changeRole.mutate({ userId, role: r });
          }}
          onRemove={(userId) => {
            changeRole.reset();
            remove.mutate(userId);
          }}
        />
      ) : members.isError ? (
        <p role="alert">{translate(errorMessage(members.error))}</p>
      ) : (
        <p>Cargando…</p>
      )}
      {memberError ? <p role="alert">{translate(errorMessage(memberError))}</p> : null}

      {confirmLeave ? (
        <p>
          ¿Seguro que quieres salir de {active.data?.name}? Perderás el acceso.{' '}
          <button type="button" disabled={leave.isPending} onClick={() => leave.mutate()}>
            Sí, salir
          </button>{' '}
          <button type="button" onClick={() => setConfirmLeave(false)}>
            Cancelar
          </button>
        </p>
      ) : (
        <button type="button" onClick={() => setConfirmLeave(true)}>
          Salir de la empresa
        </button>
      )}
      {leave.error ? <p role="alert">{translate(errorMessage(leave.error))}</p> : null}

      {invitations.data ? (
        <InvitationsSection
          invitations={invitations.data}
          invitePending={invite.isPending}
          inviteError={invite.error ? errorMessage(invite.error) : undefined}
          inviteFieldErrors={fieldErrors(invite.error)}
          inviteKey={inviteKey}
          busyId={resend.isPending ? resend.variables : revoke.isPending ? revoke.variables : undefined}
          actionError={invitationError ? errorMessage(invitationError) : undefined}
          onInvite={(email, r) => invite.mutate({ email, role: r }, { onSuccess: () => setInviteKey((k) => k + 1) })}
          onResend={(id) => resend.mutate(id)}
          onRevoke={(id) => revoke.mutate(id)}
        />
      ) : null}
    </section>
  );
}
