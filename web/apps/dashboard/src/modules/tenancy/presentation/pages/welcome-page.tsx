import { FormStatus } from '@omni/ui/components/form-alert';
import { PageHeader } from '@omni/ui/components/page-header';
import { useTranslation } from 'react-i18next';

import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { TenantCreationDisabledError } from '../../domain/errors';
import { CreateTenantForm } from '../components/create-tenant-form';
import { useCreateTenant } from '../hooks/mutations';
import { errorMessage, fieldErrors } from '../view-models/messages';

/** Without companies (spec 0004 §9): create one, or wait for an invitation. */
export function WelcomePage() {
  const { t } = useTranslation();
  const create = useCreateTenant();
  useDocumentTitle('tenancy.welcome.title');
  // There is no way to know beforehand: once the backend says it is off, only the text stays.
  const disabled = create.error instanceof TenantCreationDisabledError;
  return (
    <section>
      <PageHeader title={t('tenancy.welcome.title')} description={t('tenancy.welcome.intro')} />
      {disabled ? (
        <FormStatus>{t('tenancy.welcome.disabled')}</FormStatus>
      ) : (
        <>
          <h2 className="mb-3 text-base font-semibold">{t('tenancy.welcome.createTitle')}</h2>
          <CreateTenantForm
            pending={create.isPending}
            error={create.error ? errorMessage(create.error) : undefined}
            fieldErrors={fieldErrors(create.error)}
            onSubmit={(name) => create.mutate({ name, timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone })}
          />
        </>
      )}
    </section>
  );
}
