import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import type { Member } from '../../domain/member';
import { ROLES, type Role } from '../../domain/role';

export interface MembersListProps {
  members: Member[];
  canManage: boolean;
  /** The member whose change is in flight. */
  busyId?: string;
  onChangeRole: (userId: string, role: Role) => void;
  onRemove: (userId: string) => void;
}

/** Members with their role; admins change roles and remove (asking first). */
export function MembersList({ members, canManage, busyId, onChangeRole, onRemove }: MembersListProps) {
  // Local UI state only: which row asks "¿seguro?".
  const { t } = useTranslation();
  const [confirming, setConfirming] = useState<string | null>(null);
  return (
    <table>
      <caption>Miembros</caption>
      <thead>
        <tr>
          <th scope="col">Nombre</th>
          <th scope="col">Email</th>
          <th scope="col">Rol</th>
          {canManage ? <th scope="col">Acciones</th> : null}
        </tr>
      </thead>
      <tbody>
        {members.map((m) => (
          <tr key={m.userId}>
            <td>{m.displayName}</td>
            <td>{m.email}</td>
            <td>
              {canManage ? (
                <select
                  aria-label={`Rol de ${m.displayName}`}
                  value={m.role}
                  disabled={busyId === m.userId}
                  onChange={(e) => onChangeRole(m.userId, e.target.value as Role)}
                >
                  {ROLES.map((r) => (
                    <option key={r} value={r}>
                      {t(`tenancy.roles.${r}`)}
                    </option>
                  ))}
                </select>
              ) : (
                t(`tenancy.roles.${m.role}`)
              )}
            </td>
            {canManage ? (
              <td>
                {confirming === m.userId ? (
                  <>
                    <span>¿Quitar a {m.displayName}?</span>{' '}
                    <button
                      type="button"
                      onClick={() => {
                        setConfirming(null);
                        onRemove(m.userId);
                      }}
                    >
                      Sí, quitar
                    </button>{' '}
                    <button type="button" onClick={() => setConfirming(null)}>
                      Cancelar
                    </button>
                  </>
                ) : (
                  <button type="button" disabled={busyId === m.userId} onClick={() => setConfirming(m.userId)}>
                    Quitar a {m.displayName}
                  </button>
                )}
              </td>
            ) : null}
          </tr>
        ))}
      </tbody>
    </table>
  );
}
