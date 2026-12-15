import { Button } from '@omni/ui/components/button';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { TextField } from '@omni/ui/components/text-field';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { formatDateTime } from '@/shared/i18n/format';

import { type ConnectionHealth, MAX_SILENCE_HOURS } from '../../domain/health';
import { HealthDot } from './health-dot';

export interface HealthPanelProps {
  health: ConnectionHealth;
  timeZone: string;
  /** Administrators of the inbox check it and change the silence alert. */
  canManage: boolean;
  /** The request to check is in flight. */
  requesting: boolean;
  /** A check was queued just now. */
  queued: boolean;
  checkError?: string;
  onCheck: () => void;
  savingSilence: boolean;
  silenceSaved: boolean;
  silenceError?: string;
  /** 0 turns the alert off. */
  onSaveSilence: (hours: number) => void;
}

/** Health of the connection (spec 0023 §8): the state, why, what the channel said and the receipts. */
export function HealthPanel(p: HealthPanelProps) {
  const { t, i18n } = useTranslation();
  const when = (d: Date) => formatDateTime(d, i18n.language, p.timeZone);
  const h = p.health;
  const providerValue = (k: string, v: string) => (k === 'webhook' ? t(`inboxHealth.webhookValues.${v}`, v) : v);
  const providerEntries = Object.entries(h.provider);
  return (
    <div className="flex flex-col gap-6">
      <section className="flex flex-col gap-2" aria-labelledby="health-title">
        <div className="flex flex-wrap items-center gap-3">
          <h2 id="health-title" className="text-lg font-semibold">
            {t('inboxHealth.title')}
          </h2>
          <HealthDot state={h.state} />
        </div>
        <p className="text-sm text-muted-foreground">
          {h.active ? t(`inboxHealth.stateHelp.${h.state}`) : t('inboxHealth.inactive')}
        </p>
        <p className="text-sm text-muted-foreground">
          {h.checkedAt ? t('inboxHealth.checkedAt', { when: when(h.checkedAt) }) : t('inboxHealth.neverChecked')}
          {h.active && h.nextCheckAt ? ` · ${t('inboxHealth.nextCheckAt', { when: when(h.nextCheckAt) })}` : null}
        </p>
        {p.canManage && h.active ? (
          <div className="flex flex-col gap-2">
            <div>
              <Button type="button" variant="outline" disabled={p.requesting || h.checking} onClick={p.onCheck}>
                {h.checking || p.requesting ? t('inboxHealth.checking') : t('inboxHealth.checkNow')}
              </Button>
            </div>
            {p.queued && !p.checkError ? <FormStatus>{t('inboxHealth.checkQueued')}</FormStatus> : null}
            <FormError message={p.checkError} />
          </div>
        ) : null}
      </section>

      {h.reasons.length > 0 ? (
        <section className="flex flex-col gap-2" aria-labelledby="health-reasons">
          <h3 id="health-reasons" className="font-medium">
            {t('inboxHealth.reasons')}
          </h3>
          <ul className="flex flex-col gap-2">
            {h.reasons.map((r) => (
              <li key={r.code} className="rounded-md border p-3 text-sm">
                <p>{t(`inboxHealth.reason.${r.code}`)}</p>
                <p className="text-xs text-muted-foreground">{t('inboxHealth.since', { when: when(r.since) })}</p>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      {providerEntries.length > 0 ? (
        <section className="flex flex-col gap-2" aria-labelledby="health-provider">
          <h3 id="health-provider" className="font-medium">
            {t('inboxHealth.provider')}
          </h3>
          <dl className="grid grid-cols-1 gap-x-6 gap-y-1 text-sm sm:grid-cols-[max-content_1fr]">
            {providerEntries.map(([k, v]) => (
              <div key={k} className="contents">
                <dt className="text-muted-foreground">{t(`inboxHealth.providerKeys.${k}`, k)}</dt>
                <dd>{providerValue(k, v)}</dd>
              </div>
            ))}
          </dl>
        </section>
      ) : null}

      <section className="flex flex-col gap-2" aria-labelledby="health-receipts">
        <h3 id="health-receipts" className="font-medium">
          {t('inboxHealth.receipts')}
        </h3>
        <dl className="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <div className="rounded-md border p-3">
            <dt className="text-xs text-muted-foreground">{t('inboxHealth.failed')}</dt>
            <dd className="text-2xl font-semibold">{h.receipts.failed}</dd>
          </div>
          <div className="rounded-md border p-3">
            <dt className="text-xs text-muted-foreground">{t('inboxHealth.stalePending')}</dt>
            <dd className="text-2xl font-semibold">{h.receipts.stalePending}</dd>
          </div>
          <div className="rounded-md border p-3">
            <dt className="text-xs text-muted-foreground">{t('inboxHealth.lastReceived')}</dt>
            <dd className="text-sm font-medium">
              {h.receipts.lastReceivedAt ? when(h.receipts.lastReceivedAt) : t('inboxHealth.never')}
            </dd>
          </div>
        </dl>
      </section>

      {p.canManage ? (
        <SilenceForm
          key={h.silenceAlertHours ?? 0}
          hours={h.silenceAlertHours}
          saving={p.savingSilence}
          saved={p.silenceSaved}
          error={p.silenceError}
          onSave={p.onSaveSilence}
        />
      ) : null}
    </div>
  );
}

function SilenceForm(p: {
  hours: number | null;
  saving: boolean;
  saved: boolean;
  error?: string;
  onSave: (hours: number) => void;
}) {
  const { t } = useTranslation();
  const [value, setValue] = useState(String(p.hours ?? 0));
  const [invalid, setInvalid] = useState(false);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const n = Number(value);
    if (!/^\d+$/.test(value.trim()) || n > MAX_SILENCE_HOURS) {
      setInvalid(true);
      return;
    }
    setInvalid(false);
    p.onSave(n);
  };
  return (
    <section className="flex flex-col gap-2" aria-labelledby="health-silence">
      <h3 id="health-silence" className="font-medium">
        {t('inboxHealth.silence')}
      </h3>
      <form className="flex max-w-sm flex-col gap-3" onSubmit={submit} noValidate>
        <TextField
          id="silence-hours"
          label={t('inboxHealth.silenceHours')}
          hint={t('inboxHealth.silenceHelp')}
          error={invalid ? t('inboxHealth.silenceInvalid') : undefined}
          inputMode="numeric"
          value={value}
          onChange={(e) => setValue(e.target.value)}
        />
        <div>
          <Button type="submit" disabled={p.saving}>
            {t('inboxHealth.silenceSave')}
          </Button>
        </div>
        {p.saved && !p.error ? <FormStatus>{t('inboxHealth.silenceSaved')}</FormStatus> : null}
        <FormError message={p.error} />
      </form>
    </section>
  );
}
