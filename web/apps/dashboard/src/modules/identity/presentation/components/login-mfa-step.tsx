import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { FieldGroup } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { PageHeader } from '@omni/ui/components/page-header';
import { TextField } from '@omni/ui/components/text-field';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

import { isCompleteCode } from '../../domain/mfa';
import { MfaCodeField } from './mfa-code-field';

export interface LoginMfaStepProps {
  /** verify: the code of the app or a backup code; enroll: the setup a company requires. */
  mode: 'verify' | 'enroll';
  useBackup: boolean;
  onToggleBackup: () => void;
  code: string;
  onCodeChange: (code: string) => void;
  backupCode: string;
  onBackupCodeChange: (code: string) => void;
  /** Which second steps the person has (spec 0046): the app's code, a passkey, or both. */
  hasApp: boolean;
  hasPasskey: boolean;
  onUsePasskey: () => void;
  /** Remember this browser for 30 days (spec 0046). */
  remember: boolean;
  onRememberChange: (remember: boolean) => void;
  pending: boolean;
  error?: string;
  onSubmit: () => void;
  onBack: () => void;
  /** enroll: the QR and code panel, or the backup codes once it is set up. */
  enroll?: ReactNode;
}

/** The second step of a login (spec 0036 §4). */
export function LoginMfaStep(props: LoginMfaStepProps) {
  const { t } = useTranslation();
  const ready = props.useBackup ? props.backupCode.trim().length > 0 : isCompleteCode(props.code);
  return (
    <section>
      <PageHeader title={t(props.mode === 'enroll' ? 'mfa.login.enrollTitle' : 'mfa.login.title')} />
      {props.mode === 'enroll' ? (
        <FieldGroup>
          <p className="text-sm text-muted-foreground">{t('mfa.login.enrollHelp')}</p>
          {props.enroll}
          <FormError message={props.error} />
        </FieldGroup>
      ) : (
        <form
          noValidate
          onSubmit={(e) => {
            e.preventDefault();
            if (ready) props.onSubmit();
          }}
        >
          <FieldGroup>
            <p className="text-sm text-muted-foreground">
              {t(
                !props.hasApp ? 'mfa.passkeys.loginHelp' : props.useBackup ? 'mfa.login.backupHelp' : 'mfa.login.help',
              )}
            </p>
            {!props.hasApp ? null : props.useBackup ? (
              <TextField
                id="mfa-login-backup"
                label={t('mfa.backupCode')}
                value={props.backupCode}
                onChange={(e) => props.onBackupCodeChange(e.target.value)}
                autoComplete="off"
                autoFocus
              />
            ) : (
              <MfaCodeField
                id="mfa-login-code"
                label={t('mfa.code')}
                value={props.code}
                onChange={props.onCodeChange}
                autoFocus
              />
            )}
            <div className="flex flex-col gap-1">
              <CheckboxField
                id="mfa-login-remember"
                label={t('mfa.login.remember')}
                checked={props.remember}
                onCheckedChange={props.onRememberChange}
              />
              <p className="text-xs text-muted-foreground">{t('mfa.login.rememberHelp')}</p>
            </div>
            <FormError message={props.error} />
            {props.hasApp ? (
              <Button type="submit" disabled={props.pending || !ready}>
                {props.pending ? t('mfa.verifying') : t('mfa.verify')}
              </Button>
            ) : null}
            {props.hasPasskey ? (
              <Button
                type="button"
                variant={props.hasApp ? 'outline' : 'default'}
                disabled={props.pending}
                onClick={props.onUsePasskey}
              >
                {t('mfa.passkeys.use')}
              </Button>
            ) : null}
            {props.hasApp ? (
              <Button type="button" variant="link" className="w-fit px-0" onClick={props.onToggleBackup}>
                {t(props.useBackup ? 'mfa.useApp' : 'mfa.useBackup')}
              </Button>
            ) : null}
          </FieldGroup>
        </form>
      )}
      <Button type="button" variant="outline" className="mt-6 w-full" onClick={props.onBack}>
        {t('mfa.login.back')}
      </Button>
    </section>
  );
}
