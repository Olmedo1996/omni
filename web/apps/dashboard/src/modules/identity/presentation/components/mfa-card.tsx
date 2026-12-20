import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { SectionCard } from '@omni/ui/components/section-card';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

export interface MfaCardProps {
  enabled: boolean;
  required: boolean;
  locked: boolean;
  lowCodes: boolean;
  /** "You have 7 backup codes left", translated. */
  codesLeft?: string;
  /** A step in progress (password, QR, codes…); the buttons hide while it shows. */
  step?: ReactNode;
  done?: string;
  loadError?: string;
  onEnable: () => void;
  onDisable: () => void;
  onRegenerate: () => void;
}

/** Two-step sign-in in the profile (spec 0036 §9). */
export function MfaCard(props: MfaCardProps) {
  const { t } = useTranslation();
  return (
    <SectionCard title={t('mfa.title')}>
      <div className="flex items-center gap-2">
        <Badge variant={props.enabled ? 'default' : 'outline'}>
          {props.enabled ? t('mfa.statusOn') : t('mfa.statusOff')}
        </Badge>
        {props.codesLeft ? <span className="text-sm text-muted-foreground">{props.codesLeft}</span> : null}
      </div>
      <p className="text-sm text-muted-foreground">{t('mfa.description')}</p>
      <FormError message={props.loadError} />
      {props.required ? <FormError message={t('mfa.requiredByCompany')} /> : null}
      {props.lowCodes ? <FormError message={t('mfa.lowCodes')} /> : null}
      {props.done ? <FormStatus>{props.done}</FormStatus> : null}
      {props.step ??
        (props.enabled ? (
          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" variant="outline" onClick={props.onRegenerate}>
              {t('mfa.newBackupCodes')}
            </Button>
            {props.locked ? (
              <span className="text-sm text-muted-foreground">{t('mfa.cannotDisable')}</span>
            ) : (
              <Button type="button" variant="outline" onClick={props.onDisable}>
                {t('mfa.disable')}
              </Button>
            )}
          </div>
        ) : (
          <Button type="button" className="w-fit" onClick={props.onEnable}>
            {t('mfa.enable')}
          </Button>
        ))}
    </SectionCard>
  );
}
