import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { NativeSelect, NativeSelectOption } from '@omni/ui/components/native-select';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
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
  const { t } = useTranslation();
  return (
    <Table>
      <TableCaption className="sr-only">{t('tenancy.members.title')}</TableCaption>
      <TableHeader>
        <TableRow>
          <TableHead scope="col">{t('tenancy.members.member')}</TableHead>
          <TableHead scope="col">{t('tenancy.members.role')}</TableHead>
          {canManage ? <TableHead scope="col">{t('tenancy.members.actions')}</TableHead> : null}
        </TableRow>
      </TableHeader>
      <TableBody>
        {members.map((m) => (
          <TableRow key={m.userId}>
            {/* Name and email share the cell, which wraps: the table fits narrow screens. */}
            <TableCell className="whitespace-normal">
              <span className="block font-medium wrap-anywhere">{m.displayName}</span>
              <span className="block text-muted-foreground wrap-anywhere">{m.email}</span>
            </TableCell>
            <TableCell>
              {canManage ? (
                <NativeSelect
                  aria-label={t('tenancy.members.roleOf', { name: m.displayName })}
                  value={m.role}
                  disabled={busyId === m.userId}
                  onChange={(e) => onChangeRole(m.userId, e.target.value as Role)}
                >
                  {ROLES.map((r) => (
                    <NativeSelectOption key={r} value={r}>
                      {t(`tenancy.roles.${r}`)}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              ) : (
                <Badge variant="secondary">{t(`tenancy.roles.${m.role}`)}</Badge>
              )}
            </TableCell>
            {canManage ? (
              <TableCell>
                <ConfirmDialog
                  trigger={
                    <Button
                      type="button"
                      variant="outline"
                      disabled={busyId === m.userId}
                      aria-label={t('tenancy.members.removeNamed', { name: m.displayName })}
                    >
                      {t('tenancy.members.remove')}
                    </Button>
                  }
                  title={t('tenancy.members.removeConfirm', { name: m.displayName })}
                  description={t('tenancy.members.removeDescription')}
                  confirmLabel={t('tenancy.members.yesRemove')}
                  cancelLabel={t('tenancy.members.cancel')}
                  onConfirm={() => onRemove(m.userId)}
                />
              </TableCell>
            ) : null}
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}
