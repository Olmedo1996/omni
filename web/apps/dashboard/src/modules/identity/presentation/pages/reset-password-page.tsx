import { PageHeader } from '@omni/ui/components/page-header';
import { getRouteApi, Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';

import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { InvalidTokenError, ValidationError } from '../../domain/errors';
import { FormError, FormStatus } from '../components/form-alert';
import { ResetPasswordForm } from '../components/reset-password-form';
import { TEXT_LINK } from '../components/text-link';
import { useResetPasswordForm } from '../hooks/forms/use-account-forms';
import { useResetPassword } from '../hooks/mutations/use-account-mutations';
import { useTokenFromUrl } from '../hooks/use-token-from-url';
import { formErrorMessage, toFieldMessages } from '../view-models/auth-error';

const route = getRouteApi('/public/reset-password');

function InvalidLink() {
  const { t } = useTranslation();
  return (
    <section>
      <PageHeader title={t('identity.verify.invalidTitle')} />
      <FormError message={formErrorMessage(new InvalidTokenError())} />
      <p className="mt-6">
        <Link to="/forgot-password" className={TEXT_LINK}>
          {t('identity.reset.newLink')}
        </Link>
      </p>
    </section>
  );
}

/** Keeps the token in memory (removed from the URL on open) and sends it with the new password. */
export function ResetPasswordPage() {
  const { t } = useTranslation();
  const token = useTokenFromUrl(route.useSearch().token);
  const form = useResetPasswordForm();
  const reset = useResetPassword();
  useDocumentTitle('identity.reset.title');

  if (!token || reset.error instanceof InvalidTokenError) return <InvalidLink />;
  if (reset.isSuccess) {
    return (
      <section>
        <PageHeader title={t('identity.reset.doneTitle')} />
        <FormStatus>{t('identity.reset.doneBody')}</FormStatus>
        <p className="mt-6">
          <Link to="/login" className={TEXT_LINK}>
            {t('identity.login.title')}
          </Link>
        </p>
      </section>
    );
  }
  const err = reset.error;
  return (
    <ResetPasswordForm
      form={form}
      pending={reset.isPending}
      onSubmit={({ password }) =>
        reset.mutate(
          { token, password },
          {
            onError: (e) => {
              const { password: message } = toFieldMessages(e, { password: 'password' } as const);
              if (message) form.setError('password', { message });
            },
          },
        )
      }
      error={err && !(err instanceof ValidationError) ? formErrorMessage(err) : undefined}
    />
  );
}
