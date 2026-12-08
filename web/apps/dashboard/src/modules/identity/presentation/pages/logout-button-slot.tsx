import { Button } from '@omni/ui/components/button';
import { useNavigate } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';

import { useTranslateMessage } from '@/shared/i18n/message';

import { useLogout } from '../hooks/mutations/use-logout';
import { formErrorMessage } from '../view-models/auth-error';

/** "Log out" for the pages behind the guard that have no menu. */
export function LogoutButtonSlot() {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const logout = useLogout();
  const navigate = useNavigate();
  return (
    <>
      <Button
        type="button"
        variant="ghost"
        disabled={logout.isPending}
        onClick={() => logout.mutate(undefined, { onSuccess: () => void navigate({ to: '/login' }) })}
      >
        {t('common.logout')}
      </Button>
      {logout.error ? <p role="alert">{translate(formErrorMessage(logout.error))}</p> : null}
    </>
  );
}
