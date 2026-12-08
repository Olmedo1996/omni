import { useNavigate } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';

import { useTranslateMessage } from '@/shared/i18n/message';
import { isLocale, LOCALES } from '@/shared/preferences/locale';
import { THEMES, useTheme } from '@/shared/preferences/theme';

import { UserMenu } from '../components/user-menu';
import { useChangeLocale } from '../hooks/mutations/use-change-locale';
import { useLogout } from '../hooks/mutations/use-logout';
import { useCurrentUser } from '../hooks/queries/use-current-user';
import { formErrorMessage } from '../view-models/auth-error';

/** The user menu, connected: app/ places it at the bottom of the sidebar. */
export function UserMenuSlot() {
  const { t, i18n } = useTranslation();
  const translate = useTranslateMessage();
  const user = useCurrentUser();
  const locale = useChangeLocale();
  const [theme, setTheme] = useTheme();
  const logout = useLogout();
  const navigate = useNavigate();
  if (!user.data) return null;
  return (
    <UserMenu
      name={user.data.displayName}
      email={user.data.email}
      language={{
        label: t('common.language'),
        value: isLocale(i18n.language) ? i18n.language : 'es',
        options: LOCALES.map((value) => ({ value, label: t(`common.languages.${value}`) })),
        onChange: locale.change,
        disabled: !locale.ready,
      }}
      theme={{
        label: t('common.theme'),
        value: theme,
        options: THEMES.map((value) => ({ value, label: t(`common.themes.${value}`) })),
        onChange: setTheme,
      }}
      profileLabel={t('common.shell.profile')}
      logoutLabel={t('common.logout')}
      logoutPending={logout.isPending}
      onLogout={() => logout.mutate(undefined, { onSuccess: () => void navigate({ to: '/login' }) })}
      error={
        logout.error
          ? translate(formErrorMessage(logout.error))
          : locale.failed
            ? t('common.languageNotSaved')
            : undefined
      }
    />
  );
}
