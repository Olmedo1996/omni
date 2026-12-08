import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { PageHeader } from '@omni/ui/components/page-header';
import { TEXT_LINK } from '@omni/ui/lib/utils';
import { Link, useNavigate } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';

import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { SetupDoneError } from '../../domain/errors';
import { SetupForm } from '../components/setup-form';
import { useRunSetup } from '../hooks/mutations';
import { useSetupStatus } from '../hooks/queries';
import { errorMessage, fieldErrors } from '../view-models/messages';

/** /setup: only while no company exists; at the end, to the login. */
export function SetupPage() {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const status = useSetupStatus();
  const setup = useRunSetup();
  const navigate = useNavigate();
  useDocumentTitle('tenancy.setup.title');

  let body: React.ReactNode;
  if (status.isPending) body = <p role="status">{t('common.loading')}</p>;
  else if (status.isError) body = <FormError message={translate(errorMessage(status.error))} />;
  else if (!status.data.available || setup.error instanceof SetupDoneError)
    body = (
      <FormStatus>
        {t('tenancy.errors.setupDone')}{' '}
        <Link to="/login" className={TEXT_LINK}>
          {t('tenancy.invite.login')}
        </Link>
      </FormStatus>
    );
  else
    body = (
      <SetupForm
        pending={setup.isPending}
        error={setup.error ? errorMessage(setup.error) : undefined}
        fieldErrors={fieldErrors(setup.error)}
        onSubmit={(input) =>
          setup.mutate(
            { ...input, timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone },
            { onSuccess: () => void navigate({ to: '/login', search: { email: input.email.trim() } }) },
          )
        }
      />
    );
  return (
    <section>
      <PageHeader title={t('tenancy.setup.title')} />
      {body}
    </section>
  );
}
