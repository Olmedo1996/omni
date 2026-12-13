import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@omni/ui/components/select';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { Trash2Icon } from 'lucide-react';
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
          {canManage ? (
            <TableHead scope="col">
              <span className="sr-only sm:not-sr-only">{t('tenancy.members.actions')}</span>
            </TableHead>
          ) : null}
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
                <Select
                  value={m.role}
                  disabled={busyId === m.userId}
                  onValueChange={(v) => onChangeRole(m.userId, v as Role)}
                >
                  <SelectTrigger size="sm" aria-label={t('tenancy.members.roleOf', { name: m.displayName })}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent position="popper">
                    {ROLES.map((r) => (
                      <SelectItem key={r} value={r}>
                        {t(`tenancy.roles.${r}`)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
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
                      {/* Only the icon on narrow screens: the table has to fit. */}
                      <Trash2Icon aria-hidden="true" className="sm:hidden" />
                      <span className="hidden sm:inline">{t('tenancy.members.remove')}</span>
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
