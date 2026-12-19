// What the shell shows of the installable panel (spec 0030 §9.1): "Install Omni" in the profile
// menu and the notice of a new version.
import { Button } from '@omni/ui/components/button';
import { DropdownMenuItem, DropdownMenuLabel, DropdownMenuSeparator } from '@omni/ui/components/dropdown-menu';
import { DownloadIcon } from 'lucide-react';
import { useSyncExternalStore } from 'react';
import { useTranslation } from 'react-i18next';

import i18n from '@/shared/i18n';
import { pwa as enPwa } from '@/shared/i18n/locales/en/pwa';
import { pwa as esPwa } from '@/shared/i18n/locales/es/pwa';
import { applyUpdate, canInstall, hasUpdate, install, iosInstallable, subscribePwa } from '@/shared/pwa/pwa';

// These texts load with the shell, not with the app (ADR-0023 budget).
i18n.addResourceBundle('es', 'translation', { pwa: esPwa }, true, true);
i18n.addResourceBundle('en', 'translation', { pwa: enPwa }, true, true);

/** The entry of the profile menu: the browser's install offer, or the steps on iPhone and iPad. */
export function InstallMenuEntry() {
  const { t } = useTranslation();
  const offer = useSyncExternalStore(subscribePwa, canInstall);
  if (offer) {
    return (
      <>
        <DropdownMenuSeparator />
        <DropdownMenuItem onSelect={() => void install()}>
          <DownloadIcon aria-hidden="true" />
          {t('pwa.install')}
        </DropdownMenuItem>
      </>
    );
  }
  if (!iosInstallable()) return null;
  return (
    <>
      <DropdownMenuSeparator />
      <DropdownMenuLabel>
        <span className="block">{t('pwa.iosTitle')}</span>
        <span className="block font-normal text-muted-foreground">{t('pwa.iosSteps')}</span>
      </DropdownMenuLabel>
    </>
  );
}

/** "There is a new version", with the button that loads it. */
export function UpdateNotice() {
  const { t } = useTranslation();
  const update = useSyncExternalStore(subscribePwa, hasUpdate);
  if (!update) return null;
  return (
    <div
      role="status"
      className="fixed right-4 bottom-4 z-50 flex items-center gap-3 rounded-lg border bg-popover px-4 py-3 text-sm shadow-lg"
    >
      {t('pwa.update')}
      <Button size="sm" onClick={applyUpdate}>
        {t('pwa.reload')}
      </Button>
    </div>
  );
}
