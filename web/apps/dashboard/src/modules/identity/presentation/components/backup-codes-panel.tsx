import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { FieldGroup } from '@omni/ui/components/field';
import { useTranslation } from 'react-i18next';

export interface BackupCodesPanelProps {
  codes: string[];
  copied: boolean;
  confirmed: boolean;
  onCopy: () => void;
  onDownload: () => void;
  onPrint: () => void;
  onConfirmChange: (confirmed: boolean) => void;
  onContinue: () => void;
}

/** The backup codes, shown once, with ways to keep them; continuing needs "I saved them". */
export function BackupCodesPanel(props: BackupCodesPanelProps) {
  const { t } = useTranslation();
  return (
    <FieldGroup>
      <h3 className="text-sm font-medium">{t('mfa.backupTitle')}</h3>
      <p className="text-sm text-muted-foreground">{t('mfa.backupHelp')}</p>
      <ul aria-label={t('mfa.backupTitle')} className="grid grid-cols-2 gap-2 font-mono text-sm">
        {props.codes.map((c) => (
          <li key={c} className="rounded border px-2 py-1 text-center">
            {c}
          </li>
        ))}
      </ul>
      <div className="flex flex-wrap gap-2">
        <Button type="button" variant="outline" onClick={props.onCopy}>
          {props.copied ? t('mfa.copied') : t('mfa.copy')}
        </Button>
        <Button type="button" variant="outline" onClick={props.onDownload}>
          {t('mfa.download')}
        </Button>
        <Button type="button" variant="outline" onClick={props.onPrint}>
          {t('mfa.print')}
        </Button>
      </div>
      <CheckboxField
        id="mfa-codes-saved"
        label={t('mfa.saved')}
        checked={props.confirmed}
        onCheckedChange={props.onConfirmChange}
      />
      <Button type="button" disabled={!props.confirmed} onClick={props.onContinue}>
        {t('mfa.continue')}
      </Button>
    </FieldGroup>
  );
}
