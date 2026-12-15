import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { useTranslation } from 'react-i18next';

import { formatDateTime } from '@/shared/i18n/format';

import type { WebhookRotation } from '../../domain/health';

export interface RotateWebhookSectionProps {
  /** omni registers the URL at the channel itself (Telegram); otherwise it is pasted (WhatsApp). */
  registers: boolean;
  /** Until when the previous URL works, from the health of the inbox. */
  previousValidUntil: Date | null;
  timeZone: string;
  rotating: boolean;
  result: WebhookRotation | null;
  error?: string;
  onRotate: () => void;
}

/** Gives the connection a new webhook URL with a grace period for the old one (spec 0023 §4). */
export function RotateWebhookSection(p: RotateWebhookSectionProps) {
  const { t, i18n } = useTranslation();
  const when = (d: Date) => formatDateTime(d, i18n.language, p.timeZone);
  return (
    <section className="flex flex-col gap-2 border-t pt-4" aria-labelledby="rotate-webhook-title">
      <h3 id="rotate-webhook-title" className="font-medium">
        {t('inboxHealth.rotate.title')}
      </h3>
      <p className="text-sm text-muted-foreground">
        {t('inboxHealth.rotate.help')}{' '}
        {p.registers ? t('inboxHealth.rotate.helpRegistered') : t('inboxHealth.rotate.helpPaste')}
      </p>
      {p.previousValidUntil && !p.result ? (
        <p className="text-sm">{t('inboxHealth.rotate.previousValid', { when: when(p.previousValidUntil) })}</p>
      ) : null}
      <div>
        <ConfirmDialog
          trigger={
            <Button type="button" variant="outline" disabled={p.rotating}>
              {t('inboxHealth.rotate.action')}
            </Button>
          }
          title={t('inboxHealth.rotate.confirm')}
          description={t('inboxHealth.rotate.confirmDescription')}
          confirmLabel={t('inboxHealth.rotate.yes')}
          cancelLabel={t('inboxes.connection.cancel')}
          onConfirm={p.onRotate}
        />
      </div>
      {p.result ? (
        <FormStatus>{t('inboxHealth.rotate.done', { when: when(p.result.previousValidUntil) })}</FormStatus>
      ) : null}
      <FormError message={p.error} />
    </section>
  );
}
