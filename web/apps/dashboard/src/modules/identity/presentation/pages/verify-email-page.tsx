import { Button } from '@omni/ui/components/button';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { PageHeader } from '@omni/ui/components/page-header';
import { TEXT_LINK } from '@omni/ui/lib/utils';
import { getRouteApi, Link } from '@tanstack/react-router';
import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';
import { InvalidTokenError } from '../../domain/errors';
import { EmailForm } from '../components/email-form';
import { useEmailForm } from '../hooks/forms/use-account-forms';
import { useResendVerification, useVerifyEmail } from '../hooks/mutations/use-account-mutations';
import { useTokenFromUrl } from '../hooks/use-token-from-url';
import { formErrorMessage } from '../view-models/auth-error';

const route = getRouteApi('/public/verify-email');

function ResendForm() {
  const { t } = useTranslation();
  const form = useEmailForm();
  const resend = useResendVerification();
  return (
    <EmailForm
      id="resend"
      form={form}
      pending={resend.isPending}
      onSubmit={({ email }) => resend.mutate(email)}
      submitLabel={t('identity.verify.resendSubmit')}
      done={resend.isSuccess ? t('identity.login.resent') : undefined}
      error={resend.error ? formErrorMessage(resend.error) : undefined}
    >
      <p>{t('identity.verify.resendHelp')}</p>
    </EmailForm>
  );
}

/** Confirms on open (the link from the email), then removes the token from the URL. */
export function VerifyEmailPage() {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const verify = useVerifyEmail();
  const { mutate } = verify;
  const token = useTokenFromUrl(
    route.useSearch().token,
    useCallback((value: string) => mutate(value), [mutate]),
  );
  useDocumentTitle('identity.verify.title');

  if (verify.isSuccess) {
    return (
      <section>
        <PageHeader title={t('identity.verify.doneTitle')} />
        <FormStatus>{t('identity.verify.doneBody')}</FormStatus>
        <p className="mt-6">
          <Link to="/login" className={TEXT_LINK}>
            {t('identity.login.title')}
          </Link>
        </p>
      </section>
    );
  }
  if (!token || verify.error instanceof InvalidTokenError) {
    return (
      <section className="flex flex-col gap-5">
        <PageHeader title={t('identity.verify.invalidTitle')} />
        <FormError message={translate(formErrorMessage(new InvalidTokenError()))} />
        <ResendForm />
      </section>
    );
  }
  if (verify.error) {
    return (
      <section className="flex flex-col gap-5">
        <PageHeader title={t('identity.verify.title')} />
        <FormError message={translate(formErrorMessage(verify.error))} />
        <Button type="button" onClick={() => mutate(token)}>
          {t('common.retry')}
        </Button>
      </section>
    );
  }
  return (
    <section>
      <PageHeader title={t('identity.verify.title')} />
      <p role="status">{t('identity.verify.confirming')}</p>
    </section>
  );
}
