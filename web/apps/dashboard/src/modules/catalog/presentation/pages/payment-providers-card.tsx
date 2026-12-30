import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { SectionCard } from '@omni/ui/components/section-card';
import { Skeleton } from '@omni/ui/components/skeleton';
import { TextField } from '@omni/ui/components/text-field';
import { CopyIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { hasTestMode, type ProviderSettings } from '../../domain/catalog';
import { useDeletePaymentProvider, usePaymentProviders, useSavePaymentProvider } from '../hooks/queries';
import { providerError } from '../view-models';

/**
 * Settings → Catálogo, «Cobros» (spec 0067 part 2, spec 0068): Mercado Pago, Stripe, Bancard,
 * Pagopar and dLocal Go, each connected with the company's own keys. The keys never come back:
 * the card shows their last characters, the address where the provider sends its notices, whether
 * they are test keys and whether orders can use it.
 */
export function PaymentProvidersCard({ canManage }: { canManage: boolean }) {
  const { t } = useTranslation();
  const providers = usePaymentProviders(canManage);
  if (!canManage) return null;
  return (
    <SectionCard title={t('catalog.providers.title')} description={t('catalog.providers.description')}>
      {providers.isPending ? (
        <Skeleton className="h-32" />
      ) : providers.isError ? (
        <FormError message={t('catalog.providers.loadError')} />
      ) : (
        <div className="flex flex-col divide-y">
          {providers.data.map((p) => (
            // Keyed by the version: a save or a disconnect starts its form again with what was saved.
            <ProviderForm key={`${p.provider}-${p.version}`} provider={p} />
          ))}
        </div>
      )}
    </SectionCard>
  );
}

function ProviderForm({ provider: p }: { provider: ProviderSettings }) {
  const { t } = useTranslation();
  const save = useSavePaymentProvider();
  const remove = useDeletePaymentProvider();
  const [enabled, setEnabled] = useState(p.connected ? p.enabled : true);
  const [testMode, setTestMode] = useState(p.testMode);
  const [secret, setSecret] = useState('');
  const [webhookSecret, setWebhookSecret] = useState('');
  const [copied, setCopied] = useState(false);
  const name = t(`catalog.providers.names.${p.provider}`);
  const problem = save.isError ? providerError(t, save.error) : null;
  const id = (s: string) => `provider-${p.provider}-${s}`;
  const changed =
    secret.trim() !== '' ||
    webhookSecret.trim() !== '' ||
    (p.connected && (enabled !== p.enabled || testMode !== p.testMode));

  return (
    <form
      className="flex flex-col gap-3 py-4 first:pt-0 last:pb-0"
      aria-label={name}
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate({ provider: p.provider, input: { enabled, testMode, secret, webhookSecret }, version: p.version });
      }}
    >
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="font-medium">{name}</h3>
        <Badge variant={p.connected && p.enabled ? 'secondary' : 'outline'}>
          {!p.connected
            ? t('catalog.providers.notConnected')
            : p.enabled
              ? t('catalog.providers.connected', { hint: p.hint ?? '' })
              : t('catalog.providers.off')}
        </Badge>
        {p.connected && p.testMode ? <Badge variant="outline">{t('catalog.providers.testBadge')}</Badge> : null}
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <TextField
          id={id('secret')}
          label={t(`catalog.providers.secret.${p.provider}`)}
          type="password"
          autoComplete="off"
          value={secret}
          placeholder={p.connected ? t('catalog.providers.keep') : ''}
          onChange={(e) => setSecret(e.target.value)}
          error={problem?.field === 'secret' ? problem.message : undefined}
        />
        <TextField
          id={id('webhook')}
          label={t(`catalog.providers.webhookSecret.${p.provider}`)}
          type="password"
          autoComplete="off"
          value={webhookSecret}
          placeholder={p.connected ? t('catalog.providers.keep') : ''}
          onChange={(e) => setWebhookSecret(e.target.value)}
          error={problem?.field === 'webhookSecret' ? problem.message : undefined}
        />
      </div>
      <p className="text-muted-foreground text-sm">{t(`catalog.providers.where.${p.provider}`)}</p>
      {p.connected && p.webhookUrl ? (
        <div className="flex flex-col gap-1">
          <label htmlFor={id('url')} className="text-sm font-medium">
            {t('catalog.providers.webhookUrl')}
          </label>
          <div className="flex gap-2">
            <Input id={id('url')} readOnly value={p.webhookUrl} className="font-mono text-xs" />
            <Button
              type="button"
              variant="outline"
              aria-label={t('catalog.providers.copy')}
              onClick={() => void navigator.clipboard?.writeText(p.webhookUrl ?? '').then(() => setCopied(true))}
            >
              <CopyIcon aria-hidden="true" />
            </Button>
          </div>
          <p className="text-muted-foreground text-sm">{t(`catalog.providers.urlHint.${p.provider}`)}</p>
          {copied ? <FormStatus>{t('catalog.providers.copied')}</FormStatus> : null}
        </div>
      ) : null}
      {hasTestMode(p.provider) ? (
        <div className="flex flex-col gap-1">
          <CheckboxField
            id={id('test')}
            label={t('catalog.providers.testMode')}
            checked={testMode}
            onCheckedChange={setTestMode}
          />
          <p className="text-muted-foreground text-sm">{t('catalog.providers.testModeHint')}</p>
        </div>
      ) : null}
      <CheckboxField
        id={id('enabled')}
        label={t('catalog.providers.enabled')}
        checked={enabled}
        onCheckedChange={setEnabled}
      />
      {problem && !problem.field ? <FormError message={problem.message} /> : null}
      {save.isSuccess ? <FormStatus>{t('catalog.providers.saved')}</FormStatus> : null}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={save.isPending || (p.connected && !changed)}>
          {p.connected ? t('catalog.providers.save') : t('catalog.providers.connect')}
        </Button>
        {p.connected ? (
          <ConfirmDialog
            trigger={
              <Button type="button" variant="outline" disabled={remove.isPending}>
                {t('catalog.providers.disconnect')}
              </Button>
            }
            title={t('catalog.providers.disconnectTitle', { name })}
            description={t('catalog.providers.disconnectBody')}
            confirmLabel={t('catalog.providers.disconnect')}
            cancelLabel={t('catalog.product.cancel')}
            onConfirm={() => remove.mutate({ provider: p.provider, version: p.version })}
          />
        ) : null}
      </div>
      {remove.isError ? <FormError message={t('catalog.providers.errors.generic')} /> : null}
    </form>
  );
}
