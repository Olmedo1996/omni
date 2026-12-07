import type { FormEvent } from 'react';

import type { Invitation } from '../../domain/member';
import { ROLES, type Role } from '../../domain/role';
import { ROLE_LABELS } from '../view-models/messages';
import { Field } from './field';

export interface InvitationsSectionProps {
  invitations: Invitation[];
  invitePending: boolean;
  inviteError?: string;
  inviteFieldErrors: Record<string, string>;
  /** Changes on each success, so the form clears. */
  inviteKey: number;
  busyId?: string;
  actionError?: string;
  onInvite: (email: string, role: Role) => void;
  onResend: (id: string) => void;
  onRevoke: (id: string) => void;
}

const dateTime = new Intl.DateTimeFormat('es', { dateStyle: 'medium', timeStyle: 'short' });

/** Admins invite by email and manage the open invitations (spec 0004 §9). */
export function InvitationsSection(props: InvitationsSectionProps) {
  const { invitations, invitePending, inviteError, inviteFieldErrors, inviteKey, busyId, actionError } = props;
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    props.onInvite(String(f.get('email') ?? ''), (f.get('role') as Role) ?? 'agent');
  };
  return (
    <section aria-labelledby="invitations-title">
      <h2 id="invitations-title">Invitaciones</h2>
      <form key={inviteKey} noValidate onSubmit={submit} aria-label="Invitar">
        <Field id="invite-email" name="email" type="email" label="Email" required error={inviteFieldErrors.email} />
        <div>
          <label htmlFor="invite-role">Rol</label>
          <select id="invite-role" name="role" defaultValue="agent">
            {ROLES.map((r) => (
              <option key={r} value={r}>
                {ROLE_LABELS[r]}
              </option>
            ))}
          </select>
        </div>
        {inviteError ? <p role="alert">{inviteError}</p> : null}
        <button type="submit" disabled={invitePending}>
          {invitePending ? 'Invitando…' : 'Invitar'}
        </button>
      </form>
      {actionError ? <p role="alert">{actionError}</p> : null}
      {invitations.length === 0 ? (
        <p>No hay invitaciones pendientes.</p>
      ) : (
        <ul aria-label="Invitaciones abiertas">
          {invitations.map((i) => (
            <li key={i.id}>
              <span>
                {i.email} · {ROLE_LABELS[i.role]} · invitado/a por {i.invitedBy.displayName || 'una cuenta borrada'} ·{' '}
                {i.status === 'expired'
                  ? 'caducada'
                  : i.lastSentAt
                    ? `caduca el ${dateTime.format(i.expiresAt)}`
                    : 'enviando…'}
              </span>{' '}
              <button type="button" disabled={busyId === i.id} onClick={() => props.onResend(i.id)}>
                Reenviar a {i.email}
              </button>{' '}
              <button type="button" disabled={busyId === i.id} onClick={() => props.onRevoke(i.id)}>
                Revocar la invitación de {i.email}
              </button>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
