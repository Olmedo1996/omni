import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
} from '@omni/ui/components/select';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { Trash2Icon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { type CustomRoleRef, choiceValue, parseChoice, type RoleChoice } from '../../domain/custom-role';
import type { Member } from '../../domain/member';
import { ROLES } from '../../domain/role';

export interface MembersListProps {
  members: Member[];
  canManage: boolean;
  /** The member whose change is in flight. */
  busyId?: string;
  /** The company's custom roles, offered after the fixed ones (spec 0056). */
  customRoles?: CustomRoleRef[];
  onChangeRole: (userId: string, choice: RoleChoice) => void;
  onRemove: (userId: string) => void;
  /** Admins only: turns off a member's two-step sign-in. Without it the column is hidden. */
  onResetMfa?: (userId: string) => void;
}

/** Members with their role; admins change roles and remove (asking first). */
export function MembersList({
  members,
  canManage,
  busyId,
  customRoles = [],
  onChangeRole,
  onRemove,
  onResetMfa,
}: MembersListProps) {
  const { t } = useTranslation();
  // The two-step column shows only to admins, the ones the API tells (spec 0036).
  const showMfa = canManage && members.some((m) => m.mfaEnabled !== undefined);
  return (
    <Table>
      <TableCaption className="sr-only">{t('tenancy.members.title')}</TableCaption>
      <TableHeader>
        <TableRow>
          <TableHead scope="col">{t('tenancy.members.member')}</TableHead>
          <TableHead scope="col">{t('tenancy.members.role')}</TableHead>
          {showMfa ? <TableHead scope="col">{t('mfa.members.column')}</TableHead> : null}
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
                  value={roleValue(m)}
                  disabled={busyId === m.userId}
                  onValueChange={(v) => {
                    const choice = parseChoice(v);
                    if (choice) onChangeRole(m.userId, choice);
                  }}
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
                    {withOwn(customRoles, m.customRole).length > 0 ? (
                      <>
                        <SelectSeparator />
                        <SelectGroup>
                          <SelectLabel>{t('roles.custom.title')}</SelectLabel>
                          {withOwn(customRoles, m.customRole).map((r) => (
                            <SelectItem key={r.id} value={choiceValue({ kind: 'custom', id: r.id })}>
                              {r.name}
                            </SelectItem>
                          ))}
                        </SelectGroup>
                      </>
                    ) : null}
                  </SelectContent>
                </Select>
              ) : (
                <Badge variant="secondary">{m.customRole?.name ?? t(`tenancy.roles.${m.role}`)}</Badge>
              )}
            </TableCell>
            {showMfa ? (
              <TableCell>
                <div className="flex flex-wrap items-center gap-2">
                  <Badge variant={m.mfaEnabled ? 'secondary' : 'outline'}>
                    {m.mfaEnabled ? t('mfa.members.on') : t('mfa.members.off')}
                  </Badge>
                  {m.mfaEnabled && onResetMfa ? (
                    <ConfirmDialog
                      trigger={
                        <Button type="button" variant="outline" size="sm" disabled={busyId === m.userId}>
                          {t('mfa.members.reset')}
                        </Button>
                      }
                      title={t('mfa.members.resetTitle', { name: m.displayName })}
                      description={t('mfa.members.resetConfirm')}
                      confirmLabel={t('mfa.members.reset')}
                      cancelLabel={t('tenancy.members.cancel')}
                      onConfirm={() => onResetMfa(m.userId)}
                    />
                  ) : null}
                </div>
              </TableCell>
            ) : null}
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

/** The select's value of a member: their custom role when they have one. */
function roleValue(m: Member): string {
  return choiceValue(m.customRole ? { kind: 'custom', id: m.customRole.id } : { kind: 'fixed', role: m.role });
}

/** The roles to offer, with the member's own even before the list of roles has loaded. */
function withOwn(roles: CustomRoleRef[], own: CustomRoleRef | null | undefined): CustomRoleRef[] {
  return own && !roles.some((r) => r.id === own.id) ? [...roles, own] : roles;
}
