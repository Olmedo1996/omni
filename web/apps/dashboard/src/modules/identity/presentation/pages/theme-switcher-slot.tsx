import { MonitorIcon, MoonIcon, SunIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { THEMES, useTheme } from '@/shared/preferences/theme';

import { PreferenceMenu } from '../components/preference-menu';

const ICONS = { light: SunIcon, dark: MoonIcon, system: MonitorIcon };

export function ThemeSwitcherSlot() {
  const { t } = useTranslation();
  const [theme, setTheme] = useTheme();
  const Icon = ICONS[theme];
  return (
    <PreferenceMenu
      label={t('common.theme')}
      icon={<Icon />}
      value={theme}
      options={THEMES.map((value) => ({ value, label: t(`common.themes.${value}`) }))}
      onChange={setTheme}
    />
  );
}
