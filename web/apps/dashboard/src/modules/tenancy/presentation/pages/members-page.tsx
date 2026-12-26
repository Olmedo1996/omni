import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { FormError } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { currentUserQueryOptions } from '@/modules/identity';
import { useContainer } from '@/shared/di/container-context';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { can } from '../../domain/role';
import { InvitationsSection } from '../components/invitations-section';
import { MembersList } from '../components/members-list';
import {
  useChangeRole,
  useInvite,
  useLeaveTenant,
  useRemoveMember,
  useResendInvitation,
  useResetMemberMfa,
  useRevokeInvitation,
} from '../hooks/mutations';
import { useActiveTenant, useCustomRoles, useInvitations, useMembers } from '../hooks/queries';
import { errorMessage, fieldErrors } from '../view-models/messages';

// The two-step texts (spec 0036) and the custom role texts (spec 0056) load with this page.
loadLazyTexts();

/** /settings/members (spec 0004 §9): members and, for admins, invitations. */
export function MembersPage() {
  const translate = useTranslateMessage();
  const { t } = useTranslation();
  useDocumentTitle('tenancy.members.title');
  const me = useQuery(currentUserQueryOptions(useContainer()));
  const active = useActiveTenant();
  const role = active.data?.role ?? 'agent';
  const canManage = can(role, 'members.manage');
  const members = useMembers();
  // Custom roles (spec 0056) only matter to whoever changes roles.
  const customRoles = useCustomRoles(canManage);
  const invitations = useInvitations(can(role, 'invitations.manage'));
  const changeRole = useChangeRole();
  const remove = useRemoveMember();
  const resetMfa = useResetMemberMfa();
  const leave = useLeaveTenant();
  const invite = useInvite();
  const resend = useResendInvitation();
  const revoke = useRevokeInvitation();
  const [inviteKey, setInviteKey] = useState(0);

  const memberError = changeRole.error ?? remove.error ?? resetMfa.error;
  const invitationError = resend.error ?? revoke.error;
  return (
    <PageContainer>
      <PageHeader title={t('tenancy.members.title')} />
      {members.data ? (
        <MembersList
          members={members.data}
          canManage={canManage}
          customRoles={customRoles.data?.items}
          busyId={
            changeRole.isPending
              ? changeRole.variables?.userId
              : remove.isPending
                ? remove.variables
                : resetMfa.isPending
                  ? resetMfa.variables
                  : undefined
          }
          onChangeRole={(userId, choice) => {
            remove.reset();
            changeRole.mutate({ userId, choice });
          }}
          onRemove={(userId) => {
            changeRole.reset();
            resetMfa.reset();
            remove.mutate(userId);
          }}
          onResetMfa={(userId) => {
            changeRole.reset();
            remove.reset();
            resetMfa.mutate(userId);
          }}
        />
      ) : members.isError ? (
        <FormError message={translate(errorMessage(members.error))} />
      ) : (
        <p role="status">{t('common.loading')}</p>
      )}
      <FormError message={memberError ? translate(errorMessage(memberError)) : undefined} />
      {resetMfa.isSuccess ? <p role="status">{t('mfa.members.resetDone')}</p> : null}

      <div>
        <ConfirmDialog
          trigger={
            <Button type="button" variant="outline" disabled={leave.isPending}>
              {t('tenancy.members.leave')}
            </Button>
          }
          title={t('tenancy.members.leaveConfirm', { company: active.data?.name ?? '' })}
          description={t('tenancy.members.leaveDescription')}
          confirmLabel={t('tenancy.members.yesLeave')}
          cancelLabel={t('tenancy.members.cancel')}
          onConfirm={() => leave.mutate()}
        />
      </div>
      <FormError message={leave.error ? translate(errorMessage(leave.error)) : undefined} />

      {invitations.data ? (
        <InvitationsSection
          invitations={invitations.data}
          timeZone={me.data?.timeZone ?? 'UTC'}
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
    </PageContainer>
  );
}
