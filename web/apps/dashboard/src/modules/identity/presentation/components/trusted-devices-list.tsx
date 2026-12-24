import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { SectionCard } from '@omni/ui/components/section-card';
import { useTranslation } from 'react-i18next';

/** One remembered device, with its dates already written for the person (spec 0046). */
export interface TrustedDeviceRow {
  id: string;
  label: string;
  remembered: string;
  lastUsed: string | null;
  expires: string;
  current: boolean;
}

export interface TrustedDevicesListProps {
  rows: TrustedDeviceRow[];
  error?: string;
  notice?: string;
  pending: boolean;
  onForget: (row: TrustedDeviceRow) => void;
  onForgetAll: () => void;
}

/** The browsers that skip the second step, each with Forget, and Forget all. */
export function TrustedDevicesList({ rows, error, notice, pending, onForget, onForgetAll }: TrustedDevicesListProps) {
  const { t } = useTranslation();
  const title = t('mfa.devices.title');
  return (
    <SectionCard title={title}>
      <p className="text-sm text-muted-foreground">{t('mfa.devices.help')}</p>
      <ul aria-label={title} className="divide-y">
        {rows.map((row) => (
          <li key={row.id} className="flex items-center gap-3 py-2">
            <div className="min-w-0 flex-1">
              <p className="flex flex-wrap items-center gap-2">
                <strong className="font-medium">{row.label}</strong>
                {row.current ? <Badge variant="secondary">{t('mfa.devices.thisDevice')}</Badge> : null}
              </p>
              <p className="text-muted-foreground">
                {t('mfa.devices.remembered', { date: row.remembered })}
                {' · '}
                {row.lastUsed ? t('mfa.devices.lastUsed', { date: row.lastUsed }) : t('mfa.devices.notUsed')}
                {' · '}
                {t('mfa.devices.expires', { date: row.expires })}
              </p>
            </div>
            <Button
              type="button"
              variant="outline"
              disabled={pending}
              aria-label={t('mfa.devices.forgetOf', { device: row.label })}
              onClick={() => onForget(row)}
            >
              {t('mfa.devices.forget')}
            </Button>
          </li>
        ))}
      </ul>
      <FormError message={error} />
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      {rows.length > 1 ? (
        <Button type="button" variant="outline" disabled={pending} onClick={onForgetAll}>
          {t('mfa.devices.forgetAll')}
        </Button>
      ) : null}
    </SectionCard>
  );
}
