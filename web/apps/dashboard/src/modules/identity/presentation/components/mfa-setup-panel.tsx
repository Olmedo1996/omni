import { Button } from '@omni/ui/components/button';
import { FieldGroup } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { useTranslation } from 'react-i18next';

import { isCompleteCode, type MfaSetup, qrImageSource } from '../../domain/mfa';
import { MfaCodeField } from './mfa-code-field';

export interface MfaSetupPanelProps {
  setup: MfaSetup;
  code: string;
  onCodeChange: (code: string) => void;
  pending: boolean;
  error?: string;
  onSubmit: () => void;
  onCancel?: () => void;
}

/** Scan the QR code (or type the key) and confirm with the first code of the app. */
export function MfaSetupPanel({ setup, code, onCodeChange, pending, error, onSubmit, onCancel }: MfaSetupPanelProps) {
  const { t } = useTranslation();
  return (
    <form
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        if (isCompleteCode(code)) onSubmit();
      }}
    >
      <FieldGroup>
        <h3 className="text-sm font-medium">{t('mfa.scanTitle')}</h3>
        <img
          src={qrImageSource(setup.qrSvg)}
          alt={t('mfa.qrAlt')}
          className="size-44 self-start rounded bg-white p-2"
        />
        <p className="text-sm text-muted-foreground">{t('mfa.scanHelp')}</p>
        <code data-testid="mfa-secret" className="w-fit rounded bg-muted px-2 py-1 font-mono text-sm select-all">
          {setup.secret}
        </code>
        <MfaCodeField id="mfa-setup-code" label={t('mfa.code')} value={code} onChange={onCodeChange} autoFocus />
        <FormError message={error} />
        <div className="flex gap-2">
          <Button type="submit" disabled={pending || !isCompleteCode(code)}>
            {pending ? t('mfa.verifying') : t('mfa.verify')}
          </Button>
          {onCancel ? (
            <Button type="button" variant="outline" onClick={onCancel}>
              {t('mfa.cancel')}
            </Button>
          ) : null}
        </div>
      </FieldGroup>
    </form>
  );
}
