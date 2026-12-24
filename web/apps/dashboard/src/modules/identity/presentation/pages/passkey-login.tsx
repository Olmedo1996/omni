import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { useTranslation } from 'react-i18next';

import { useTranslateMessage } from '@/shared/i18n/message';

import { passkeysSupported, usePasskeyLogin } from '../hooks/mutations/use-passkeys';
import { mfaErrorMessage } from '../view-models/mfa';

/** "Sign in with a passkey" on the login page (spec 0046), only where the browser has passkeys. */
export function PasskeyLogin({ onDone }: { onDone: () => void }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const login = usePasskeyLogin();
  if (!passkeysSupported()) return null;
  return (
    <div className="mt-4 flex flex-col gap-2">
      <Button
        type="button"
        variant="outline"
        className="w-full"
        disabled={login.isPending}
        onClick={() => login.mutate(undefined, { onSuccess: onDone })}
      >
        {t('mfa.passkeys.signIn')}
      </Button>
      <FormError message={translate(mfaErrorMessage(login.error))} />
    </div>
  );
}
