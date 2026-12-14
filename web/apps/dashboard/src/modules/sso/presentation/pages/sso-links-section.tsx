import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { SectionCard } from '@omni/ui/components/section-card';
import { useRouterState } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';

import { useActiveTenant } from '@/modules/tenancy';
import { useTranslateMessage } from '@/shared/i18n/message';

import { useStartLink } from '../hooks/mutations';
import { useMySsoLinks } from '../hooks/queries';
import { errorMessage, returnErrorMessage } from '../view-models/messages';

/**
 * Profile → company sign-in (spec 0022 §6.4): link the account to the active company's
 * providers. Nothing shows without a company or when the company has no active provider.
 */
export function SsoLinksSection() {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const hasCompany = Boolean(useActiveTenant().data);
  const links = useMySsoLinks(hasCompany);
  const start = useStartLink();
  // The provider sends the browser back here with ?sso_linked=1 or ?sso_error=<code>.
  const search = useRouterState({ select: (s) => s.location.search as Record<string, unknown> });

  if (!hasCompany || !links.data || links.data.length === 0) return null;
  const returned = typeof search.sso_error === 'string' ? search.sso_error : undefined;
  return (
    <SectionCard title={t('sso.links.title')}>
      <p className="text-sm text-muted-foreground">{t('sso.links.description')}</p>
      {returned ? <FormError message={translate(returnErrorMessage(returned))} /> : null}
      {search.sso_linked ? <FormStatus>{t('sso.links.linkedOk')}</FormStatus> : null}
      <ul className="flex flex-col gap-2">
        {links.data.map((l) => (
          <li key={l.providerId} className="flex items-center gap-2">
            <span className="font-medium">{l.displayName}</span>
            <span className="text-sm text-muted-foreground">{t(`sso.kinds.${l.kind}`)}</span>
            <span className="ml-auto">
              {l.linked ? (
                <Badge>{t('sso.links.linked')}</Badge>
              ) : (
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={start.isPending}
                  onClick={() => start.mutate(l.providerId)}
                >
                  {start.isPending && start.variables === l.providerId ? t('sso.links.linking') : t('sso.links.link')}
                </Button>
              )}
            </span>
          </li>
        ))}
      </ul>
      <FormError message={start.error ? translate(errorMessage(start.error)) : undefined} />
    </SectionCard>
  );
}
