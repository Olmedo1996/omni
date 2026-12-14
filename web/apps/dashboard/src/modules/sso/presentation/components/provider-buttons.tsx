import { Button } from '@omni/ui/components/button';
import { useTranslation } from 'react-i18next';

import { isOwnSignInUrl, type LoginOption } from '../../domain/sso';

/**
 * One button per provider of a company. Each is a plain link: the server answers it with a
 * redirect to the provider. A URL that is not one of our own sign-in addresses is left out.
 */
export function ProviderButtons({ options }: { options: readonly LoginOption[] }) {
  const { t } = useTranslation();
  return (
    <ul className="flex flex-col gap-2">
      {options
        .filter((o) => isOwnSignInUrl(o.startUrl))
        .map((o) => (
          <li key={o.providerId}>
            <Button asChild variant="outline" className="w-full">
              <a href={o.startUrl} data-testid={`sso-provider-${o.providerId}`}>
                {t('sso.login.continueWith', { name: o.displayName })}
              </a>
            </Button>
          </li>
        ))}
    </ul>
  );
}
