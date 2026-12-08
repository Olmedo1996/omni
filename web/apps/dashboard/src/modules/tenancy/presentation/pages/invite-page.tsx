import { Button } from '@omni/ui/components/button';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { TEXT_LINK } from '@omni/ui/lib/utils';
import { getRouteApi, Link, useNavigate } from '@tanstack/react-router';
import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';

import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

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
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  useDocumentTitle('tenancy.invite.title');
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

  if (invitation.isPending) return <InvitationLayout>{t('common.loading')}</InvitationLayout>;
  if (invitation.isError)
    return (
      <InvitationLayout>
        <FormError message={translate(errorMessage(invitation.error))} />
      </InvitationLayout>
    );

  const { preview, hasSession } = invitation.data;
  let body: React.ReactNode;
  if (hasSession) {
    body =
      accept.error instanceof EmailMismatchError ? (
        <>
          <FormError message={t('tenancy.invite.otherEmail', { email: preview.email })} />
          <Button
            type="button"
            variant="outline"
            disabled={logout.isPending}
            onClick={() => logout.mutate(undefined, { onSuccess: () => accept.reset() })}
          >
            {t('common.logout')}
          </Button>
        </>
      ) : (
        <>
          <Button type="button" disabled={accept.isPending} onClick={() => accept.mutate()}>
            {accept.isPending ? t('tenancy.invite.accepting') : t('tenancy.invite.accept')}
          </Button>
          <FormError message={accept.error ? translate(errorMessage(accept.error)) : undefined} />
        </>
      );
  } else if (preview.accountState === 'verified') {
    body = (
      <p>
        {t('tenancy.invite.hasAccount')}{' '}
        <Link to="/login" search={{ redirect: '/invite', email: preview.email }} className={TEXT_LINK}>
          {t('tenancy.invite.loginToAccept')}
        </Link>
      </p>
    );
  } else if (acceptNew.isSuccess) {
    body = (
      <FormStatus>
        {t('tenancy.invite.created')}{' '}
        <Link to="/login" search={{ email: preview.email }} className={TEXT_LINK}>
          {t('tenancy.invite.login')}
        </Link>
      </FormStatus>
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
