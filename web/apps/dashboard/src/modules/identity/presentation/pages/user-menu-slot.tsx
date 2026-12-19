import { useNavigate } from '@tanstack/react-router';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

import { AvailabilityDot, useAvailabilityChoice } from '@/modules/assignments';

import { useTranslateMessage } from '@/shared/i18n/message';
import { isLocale, LOCALES } from '@/shared/preferences/locale';
import { useNextOnResolve } from '@/shared/preferences/next-on-resolve';
import { THEMES, useTheme } from '@/shared/preferences/theme';

import { UserMenu } from '../components/user-menu';
import { useChangeLocale } from '../hooks/mutations/use-change-locale';
import { useLogout } from '../hooks/mutations/use-logout';
import { useCurrentUser } from '../hooks/queries/use-current-user';
import { formErrorMessage } from '../view-models/auth-error';

/** The user menu, connected: app/ places it at the bottom of the sidebar. */
export function UserMenuSlot({ extra }: { extra?: ReactNode } = {}) {
  const { t, i18n } = useTranslation();
  const translate = useTranslateMessage();
  const user = useCurrentUser();
  const locale = useChangeLocale();
  const [theme, setTheme] = useTheme();
  const [nextOnResolve, setNextOnResolve] = useNextOnResolve();
  const logout = useLogout();
  const navigate = useNavigate();
  const availability = useAvailabilityChoice();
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
      availability={
        availability
          ? {
              label: availability.label,
              value: availability.value,
              options: availability.options,
              onChange: (value) => availability.onChange(value as typeof availability.value),
              disabled: availability.disabled,
              dot: <AvailabilityDot tone={availability.tone} />,
              statusLabel: availability.options.find((o) => o.value === availability.value)?.label ?? '',
            }
          : undefined
      }
      more={[
        {
          label: t('common.afterResolve.label'),
          value: nextOnResolve ? 'next' : 'stay',
          options: [
            { value: 'next', label: t('common.afterResolve.next') },
            { value: 'stay', label: t('common.afterResolve.stay') },
          ],
          onChange: (value) => setNextOnResolve(value === 'next'),
        },
      ]}
      extra={extra}
      profileLabel={t('common.shell.profile')}
      logoutLabel={t('common.logout')}
      logoutPending={logout.isPending}
      onLogout={() => logout.mutate(undefined, { onSuccess: () => void navigate({ to: '/login' }) })}
      error={
        logout.error
          ? translate(formErrorMessage(logout.error))
          : locale.failed
            ? t('common.languageNotSaved')
            : availability?.error
      }
    />
  );
}
