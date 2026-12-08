import { PageHeader } from '@omni/ui/components/page-header';
import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';

import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { EmailForm } from '../components/email-form';
import { TEXT_LINK } from '../components/text-link';
import { useEmailForm } from '../hooks/forms/use-account-forms';
import { useForgotPassword } from '../hooks/mutations/use-account-mutations';
import { formErrorMessage } from '../view-models/auth-error';

export function ForgotPasswordPage() {
  const { t } = useTranslation();
  const form = useEmailForm();
  const forgot = useForgotPassword();
  useDocumentTitle('identity.forgot.title');
  return (
    <section>
      <PageHeader title={t('identity.forgot.title')} />
      <EmailForm
        id="forgot"
        autoFocus
        form={form}
        pending={forgot.isPending}
        onSubmit={({ email }) => forgot.mutate(email)}
        submitLabel={t('identity.forgot.submit')}
        done={forgot.isSuccess ? t('identity.forgot.done') : undefined}
        error={forgot.error ? formErrorMessage(forgot.error) : undefined}
      />
      <p className="mt-6">
        <Link to="/login" className={TEXT_LINK}>
          {t('identity.forgot.back')}
        </Link>
      </p>
    </section>
  );
}
