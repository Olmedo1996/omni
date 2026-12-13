import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { FormError } from '@omni/ui/components/form-alert';
import { SelectField } from '@omni/ui/components/select-field';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { useTranslation } from 'react-i18next';

import { formatDateTime } from '@/shared/i18n/format';

import type { ReceiptStatus, WebhookHealth, WebhookReceipt, WebhookSummary } from '../../domain/webhooks';

const STATUSES: readonly ReceiptStatus[] = ['pending', 'processed', 'discarded', 'failed'];
const ALL = 'all';

export interface WebhooksPanelProps {
  health: WebhookHealth;
  summary: WebhookSummary;
  items: WebhookReceipt[];
  status: ReceiptStatus | undefined;
  timeZone: string;
  hasMore: boolean;
  loadingMore: boolean;
  /** The id being replayed, if any. */
  replaying: string | null;
  error?: string;
  onStatus: (status: ReceiptStatus | undefined) => void;
  onLoadMore: () => void;
  onReplay: (receiptId: string) => void;
}

const HEALTH_VARIANT: Record<WebhookHealth, 'secondary' | 'destructive' | 'outline'> = {
  healthy: 'secondary',
  failing: 'destructive',
  backlog: 'destructive',
  waiting: 'outline',
};

/** Diagnostics of a connection: health, the last 24 hours in numbers and its receipts (spec 0017 §8). */
export function WebhooksPanel(p: WebhooksPanelProps) {
  const { t, i18n } = useTranslation();
  const when = (d: Date) => formatDateTime(d, i18n.language, p.timeZone);
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        <h2 className="text-lg font-semibold">{t('inboxes.webhooks.title')}</h2>
        <Badge variant={HEALTH_VARIANT[p.health]}>{t(`inboxes.webhooks.health.${p.health}`)}</Badge>
        <span className="text-sm text-muted-foreground">
          {p.summary.lastReceivedAt
            ? t('inboxes.webhooks.lastReceived', { when: when(p.summary.lastReceivedAt) })
            : t('inboxes.webhooks.neverReceived')}
        </span>
      </div>
      <p className="text-sm text-muted-foreground">{t(`inboxes.webhooks.healthHelp.${p.health}`)}</p>
      <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4" aria-label={t('inboxes.webhooks.last24h')}>
        {STATUSES.map((s) => (
          <div key={s} className="rounded-md border p-3">
            <dt className="text-xs text-muted-foreground">{t(`inboxes.webhooks.status.${s}`)}</dt>
            <dd className="text-2xl font-semibold">{p.summary[s]}</dd>
          </div>
        ))}
      </dl>
      <div className="max-w-xs">
        <SelectField
          id="webhook-status-filter"
          label={t('inboxes.webhooks.filter')}
          value={p.status ?? ALL}
          onValueChange={(v) => p.onStatus(v === ALL ? undefined : (v as ReceiptStatus))}
          options={[
            { value: ALL, label: t('inboxes.webhooks.allStatuses') },
            ...STATUSES.map((s) => ({ value: s, label: t(`inboxes.webhooks.status.${s}`) })),
          ]}
        />
      </div>
      <FormError message={p.error} />
      {p.items.length === 0 ? (
        <p role="status" className="text-muted-foreground">
          {t('inboxes.webhooks.empty')}
        </p>
      ) : (
        <Table>
          <TableCaption className="sr-only">{t('inboxes.webhooks.title')}</TableCaption>
          <TableHeader>
            <TableRow>
              <TableHead scope="col">{t('inboxes.webhooks.received')}</TableHead>
              <TableHead scope="col">{t('inboxes.webhooks.kind')}</TableHead>
              <TableHead scope="col">{t('inboxes.webhooks.statusColumn')}</TableHead>
              <TableHead scope="col">{t('inboxes.webhooks.replays')}</TableHead>
              <TableHead scope="col">
                <span className="sr-only">{t('inboxes.webhooks.actions')}</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {p.items.map((r) => (
              <TableRow key={r.id}>
                <TableCell>{when(r.receivedAt)}</TableCell>
                <TableCell>{t(`inboxes.webhooks.kinds.${r.kind}`)}</TableCell>
                <TableCell>
                  <Badge variant={r.status === 'failed' ? 'destructive' : 'secondary'}>
                    {t(`inboxes.webhooks.status.${r.status}`)}
                  </Badge>
                </TableCell>
                <TableCell>{r.replayCount}</TableCell>
                <TableCell className="text-right">
                  {r.status === 'failed' ? (
                    <ConfirmDialog
                      trigger={
                        <Button type="button" size="sm" variant="outline" disabled={p.replaying === r.id}>
                          {t('inboxes.webhooks.replay')}
                        </Button>
                      }
                      title={t('inboxes.webhooks.replayConfirm')}
                      description={t('inboxes.webhooks.replayDescription')}
                      confirmLabel={t('inboxes.webhooks.yesReplay')}
                      cancelLabel={t('inboxes.general.cancel')}
                      onConfirm={() => p.onReplay(r.id)}
                    />
                  ) : null}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {p.hasMore ? (
        <div>
          <Button type="button" variant="outline" disabled={p.loadingMore} onClick={p.onLoadMore}>
            {t('inboxes.webhooks.loadMore')}
          </Button>
        </div>
      ) : null}
    </div>
  );
}
