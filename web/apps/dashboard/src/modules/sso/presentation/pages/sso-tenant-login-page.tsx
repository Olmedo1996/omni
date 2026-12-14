import { Button } from '@omni/ui/components/button';
import { FormStatus } from '@omni/ui/components/form-alert';
import { PageHeader } from '@omni/ui/components/page-header';
import { Skeleton } from '@omni/ui/components/skeleton';
import { TEXT_LINK } from '@omni/ui/lib/utils';
import { getRouteApi, Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';

import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { ProviderButtons } from '../components/provider-buttons';
import { useTenantLogin } from '../hooks/queries';

const route = getRouteApi('/public/login/sso/$tenantId');

/**
 * /login/sso/{tenantId} (spec 0022 §6): the company's own sign-in page, the link an admin
 * shares and where "SSO only" sends a session that was not opened by the company's provider.
 */
export function SsoTenantLoginPage() {
  const { t } = useTranslation();
  const { tenantId } = route.useParams();
  const login = useTenantLogin(tenantId);
  useDocumentTitle('sso.login.title');

  const data = login.data;
  return (
    <section>
      <PageHeader
        title={data?.tenantName ? t('sso.login.tenantTitle', { name: data.tenantName }) : t('sso.login.title')}
        description={t('sso.login.tenantDescription')}
      />
      {login.isPending ? (
        <Skeleton className="h-10 w-full" aria-busy="true" />
      ) : login.isError ? (
        <div role="alert" className="flex flex-col items-start gap-2 text-sm">
          {t('sso.login.loadError')}
          <Button type="button" size="sm" variant="outline" onClick={() => void login.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : login.data.providers.length === 0 ? (
        <FormStatus>{t('sso.login.none')}</FormStatus>
      ) : (
        <ProviderButtons options={login.data.providers} />
      )}
      <p className="mt-6">
        <Link to="/login" className={TEXT_LINK}>
          {data && !data.passwordAllowed ? t('sso.login.back') : t('sso.login.passwordToo')}
        </Link>
      </p>
    </section>
  );
}
