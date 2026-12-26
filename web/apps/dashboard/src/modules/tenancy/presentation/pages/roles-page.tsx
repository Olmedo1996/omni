import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { Empty, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormError } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { SectionCard } from '@omni/ui/components/section-card';
import { SelectField } from '@omni/ui/components/select-field';
import { Skeleton } from '@omni/ui/components/skeleton';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import {
  BUILTIN_EXTRAS,
  type CustomRole,
  choiceValue,
  type GrantablePermission,
  parseChoice,
} from '../../domain/custom-role';
import { can, ROLES } from '../../domain/role';
import { CustomRoleForm } from '../components/custom-role-form';
import { useCreateCustomRole, useDeleteCustomRole, useUpdateCustomRole } from '../hooks/mutations';
import { useActiveTenant, useCustomRoles } from '../hooks/queries';
import { errorMessage, fieldErrors } from '../view-models/messages';

loadLazyTexts();

const NOTES = {
  admin: 'roles.builtin.adminNote',
  supervisor: 'roles.builtin.supervisorNote',
  agent: 'roles.builtin.agentNote',
} as const;

/** /settings/roles (spec 0056 §9): the fixed roles and the company's custom ones. */
export function RolesPage() {
  const { t } = useTranslation();
  useDocumentTitle('roles.title');
  const role = useActiveTenant().data?.role ?? 'agent';
  const canManage = can(role, 'members.manage');
  const roles = useCustomRoles();
  const grantable = roles.data?.grantable ?? [];

  return (
    <PageContainer>
      <PageHeader title={t('roles.title')} description={t('roles.description')} />
      <SectionCard title={t('roles.builtin.title')}>
        <ul className="flex flex-col gap-3">
          {ROLES.map((r) => (
            <li key={r} className="flex flex-col gap-1">
              <span className="font-medium">{t(`tenancy.roles.${r}`)}</span>
              <span className="text-sm text-muted-foreground">{t(NOTES[r])}</span>
              {r === 'supervisor' ? <PermissionList permissions={BUILTIN_EXTRAS.supervisor} /> : null}
            </li>
          ))}
        </ul>
      </SectionCard>
      <SectionCard title={t('roles.custom.title')}>
        {canManage && roles.data ? <CreateRoleDialog grantable={grantable} /> : null}
        {roles.isPending ? (
          <div className="flex flex-col gap-2" aria-busy="true">
            {[0, 1].map((i) => (
              <Skeleton key={i} className="h-10 w-full" />
            ))}
          </div>
        ) : roles.isError ? (
          <div role="alert" className="flex flex-col items-start gap-2 text-sm">
            <FormError message={t('common.errors.generic')} />
            <Button type="button" size="sm" variant="outline" onClick={() => void roles.refetch()}>
              {t('common.retry')}
            </Button>
          </div>
        ) : roles.data.items.length === 0 ? (
          <Empty>
            <EmptyHeader>
              <EmptyTitle>{t('roles.custom.empty')}</EmptyTitle>
            </EmptyHeader>
          </Empty>
        ) : (
          <ul className="flex flex-col divide-y">
            {roles.data.items.map((r) => (
              <li key={r.id} className="flex flex-col gap-2 py-3 first:pt-0 last:pb-0">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-medium wrap-anywhere">{r.name}</span>
                  <Badge variant="secondary">{t('roles.custom.members', { count: r.members })}</Badge>
                </div>
                {r.description ? <p className="text-sm text-muted-foreground wrap-anywhere">{r.description}</p> : null}
                {r.scope !== 'all' ? (
                  <p className="text-sm">{t('roles.custom.scope', { scope: t(`roles.scopes.${r.scope}`) })}</p>
                ) : null}
                <PermissionList permissions={r.permissions} />
                {canManage ? (
                  <div className="flex flex-wrap gap-2">
                    <EditRoleDialog role={r} grantable={grantable} />
                    <DeleteRoleDialog role={r} others={roles.data.items.filter((o) => o.id !== r.id)} />
                  </div>
                ) : null}
              </li>
            ))}
          </ul>
        )}
      </SectionCard>
    </PageContainer>
  );
}

function PermissionList({ permissions }: { permissions: readonly GrantablePermission[] }) {
  const { t } = useTranslation();
  if (permissions.length === 0) return null;
  return (
    <ul className="list-disc ps-5 text-sm">
      {permissions.map((p) => (
        <li key={p}>{t(`roles.permissions.${p}`)}</li>
      ))}
    </ul>
  );
}

function CreateRoleDialog({ grantable }: { grantable: readonly GrantablePermission[] }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const create = useCreateCustomRole();
  return (
    <div>
      <Button type="button" onClick={() => setOpen(true)}>
        {t('roles.custom.create')}
      </Button>
      <Dialog
        open={open}
        onOpenChange={(o) => {
          if (!o) create.reset();
          setOpen(o);
        }}
      >
        <DialogContent closeLabel={t('roles.close')}>
          <DialogTitle>{t('roles.form.createTitle')}</DialogTitle>
          <DialogDescription>{t('roles.description')}</DialogDescription>
          <CustomRoleForm
            id="role-create"
            grantable={grantable}
            busy={create.isPending}
            error={create.error ? errorMessage(create.error) : undefined}
            fieldErrors={fieldErrors(create.error)}
            submitLabel={t('roles.custom.create')}
            busyLabel={t('roles.form.saving')}
            onSubmit={(input) => create.mutate(input, { onSuccess: () => setOpen(false) })}
          />
        </DialogContent>
      </Dialog>
    </div>
  );
}

function EditRoleDialog({ role, grantable }: { role: CustomRole; grantable: readonly GrantablePermission[] }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const update = useUpdateCustomRole();
  return (
    <>
      <Button
        type="button"
        size="sm"
        variant="outline"
        aria-label={t('roles.custom.editNamed', { name: role.name })}
        onClick={() => setOpen(true)}
      >
        {t('roles.custom.edit')}
      </Button>
      <Dialog
        open={open}
        onOpenChange={(o) => {
          if (!o) update.reset();
          setOpen(o);
        }}
      >
        <DialogContent closeLabel={t('roles.close')}>
          <DialogTitle>{t('roles.form.editTitle')}</DialogTitle>
          <DialogDescription>{role.name}</DialogDescription>
          <CustomRoleForm
            id={`role-edit-${role.id}`}
            initial={role}
            grantable={grantable}
            busy={update.isPending}
            error={update.error ? errorMessage(update.error) : undefined}
            fieldErrors={fieldErrors(update.error)}
            submitLabel={t('roles.form.save')}
            busyLabel={t('roles.form.saving')}
            onSubmit={(input) =>
              update.mutate({ id: role.id, input, version: role.version }, { onSuccess: () => setOpen(false) })
            }
          />
        </DialogContent>
      </Dialog>
    </>
  );
}

function DeleteRoleDialog({ role, others }: { role: CustomRole; others: CustomRole[] }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const [open, setOpen] = useState(false);
  // Members go to agent unless the admin picks another role: agent is what a custom role starts from.
  const [moveTo, setMoveTo] = useState('agent');
  const remove = useDeleteCustomRole();
  const options = [
    ...ROLES.map((r) => ({ value: r, label: t(`tenancy.roles.${r}`) })),
    ...others.map((o) => ({ value: choiceValue({ kind: 'custom', id: o.id }), label: o.name })),
  ];
  const confirm = () => {
    const choice = parseChoice(moveTo);
    if (choice)
      remove.mutate({ id: role.id, version: role.version, moveTo: choice }, { onSuccess: () => setOpen(false) });
  };
  return (
    <>
      <Button
        type="button"
        size="sm"
        variant="outline"
        aria-label={t('roles.custom.deleteNamed', { name: role.name })}
        onClick={() => setOpen(true)}
      >
        {t('roles.custom.delete')}
      </Button>
      <Dialog
        open={open}
        onOpenChange={(o) => {
          if (!o) remove.reset();
          setOpen(o);
        }}
      >
        <DialogContent closeLabel={t('roles.close')}>
          <DialogTitle>{t('roles.remove.title', { name: role.name })}</DialogTitle>
          <DialogDescription>
            {role.members === 0 ? t('roles.remove.noMembers') : t('roles.remove.withMembers', { count: role.members })}
          </DialogDescription>
          {role.members > 0 ? (
            <SelectField
              id={`role-move-${role.id}`}
              label={t('roles.remove.moveTo')}
              options={options}
              value={moveTo}
              onValueChange={setMoveTo}
            />
          ) : null}
          <FormError message={remove.error ? translate(errorMessage(remove.error)) : undefined} />
          <div className="flex flex-wrap gap-2">
            <Button type="button" variant="destructive" disabled={remove.isPending} onClick={confirm}>
              {t('roles.remove.confirm')}
            </Button>
            <Button type="button" variant="outline" onClick={() => setOpen(false)}>
              {t('roles.remove.cancel')}
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}
