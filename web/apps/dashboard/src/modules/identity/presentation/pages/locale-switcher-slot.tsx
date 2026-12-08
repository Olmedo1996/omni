import { LanguagesIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { isLocale, LOCALES } from '@/shared/preferences/locale';

import { PreferenceMenu } from '../components/preference-menu';
import { useChangeLocale } from '../hooks/mutations/use-change-locale';

/** The language selector, connected; with or without a session. */
export function LocaleSwitcherSlot() {
  const { t, i18n } = useTranslation();
  const { ready, failed, change } = useChangeLocale();
  return (
    <PreferenceMenu
      label={t('common.language')}
      icon={<LanguagesIcon />}
      value={isLocale(i18n.language) ? i18n.language : 'es'}
      options={LOCALES.map((locale) => ({ value: locale, label: t(`common.languages.${locale}`) }))}
      onChange={change}
      disabled={!ready}
      error={failed ? t('common.languageNotSaved') : undefined}
    />
  );
}
