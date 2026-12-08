import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { SectionCard } from '@omni/ui/components/section-card';
import { useTranslation } from 'react-i18next';

import type { Device, SessionRow } from '../view-models/profile';

export interface SessionsListProps {
  /** Undefined while loading. */
  rows?: SessionRow[];
  loadError?: string;
  actionError?: string;
  pending: boolean;
  onRevoke: (row: SessionRow) => void;
  onRevokeOthers: () => void;
}

export function SessionsList({ rows, loadError, actionError, pending, onRevoke, onRevokeOthers }: SessionsListProps) {
  const { t } = useTranslation();
  const title = t('identity.sessions.title');
  const name = ({ browser, system, userAgent }: Device) => {
    if (browser && system) return t('identity.sessions.browserOnSystem', { browser, system });
    return browser ?? system ?? userAgent ?? t('identity.sessions.unknownDevice');
  };
  return (
    <SectionCard title={title}>
      <FormError message={loadError} />
      {rows === undefined && !loadError ? <p role="status">{t('common.loading')}</p> : null}
      {rows ? (
        <ul aria-label={title} className="divide-y">
          {rows.map((row) => (
            <li key={row.id} className="flex items-center gap-3 py-2">
              <div className="min-w-0 flex-1">
                <p className="flex flex-wrap items-center gap-2">
                  <strong className="font-medium break-all">{name(row.device)}</strong>
                  {row.current ? <Badge variant="secondary">{t('identity.sessions.thisBrowser')}</Badge> : null}
                </p>
                <p className="text-muted-foreground">
                  {row.ip ? `${row.ip} · ` : null}
                  {t('identity.sessions.lastActivity', { date: row.lastActivity })}
                </p>
              </div>
              <Button
                type="button"
                variant="outline"
                disabled={pending}
                aria-label={
                  row.current
                    ? t('identity.sessions.closeThis')
                    : t('identity.sessions.closeOf', { device: name(row.device) })
                }
                onClick={() => onRevoke(row)}
              >
                {t('identity.sessions.close')}
              </Button>
            </li>
          ))}
        </ul>
      ) : null}
      <FormError message={actionError} />
      {rows?.some((r) => !r.current) ? (
        <Button type="button" variant="outline" disabled={pending} onClick={onRevokeOthers}>
          {t('identity.sessions.closeOthers')}
        </Button>
      ) : null}
    </SectionCard>
  );
}
