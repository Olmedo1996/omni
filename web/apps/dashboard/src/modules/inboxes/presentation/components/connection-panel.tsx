import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { SectionCard } from '@omni/ui/components/section-card';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { formatDateTime } from '@/shared/i18n/format';
import { type Message, useTranslateMessage } from '@/shared/i18n/message';

import { EMAIL_INTERNAL_CONFIG, type EmailOAuthProvider } from '../../domain/email';
import type { Inbox, Provider } from '../../domain/inbox';
import { useProviderText } from '../view-models/provider-text';
import { CopyField } from './copy-field';
import { ProviderFields } from './provider-fields';
import { StatusBadge } from './status-badge';

export interface ConnectionPanelProps {
  inbox: Inbox;
  canManage: boolean;
  /** The fields of the channel, to reconnect. Undefined while loading or unknown. */
  provider?: Provider;
  timeZone: string;
  busy: boolean;
  error?: Message;
  reconnecting: boolean;
  reconnectError?: Message;
  reconnectFieldErrors: Record<string, string>;
  reconnected: boolean;
  onDisconnect: () => void;
  /** Resolves true when it worked, so the form forgets what was typed. */
  onReconnect: (config: Record<string, string>, credentials: Record<string, string>) => Promise<boolean>;
  replacing: boolean;
  replaceError?: Message;
  replaceFieldErrors: Record<string, string>;
  replaced: boolean;
  /** New secrets for the same account (spec 0020). Resolves true when it worked. */
  onReplaceCredentials: (credentials: Record<string, string>) => Promise<boolean>;
  registering: boolean;
  registerError?: Message;
  /** Registers the webhook URL at the provider again (spec 0021). */
  onRegisterWebhook: () => void;
  /** A mailbox connected with Google or Microsoft (spec 0044): reconnect by signing in again. */
  oauth?: {
    provider: EmailOAuthProvider;
    pending: boolean;
    error?: Message;
    onReconnect: () => void;
  };
}

/** The account the inbox listens on, its webhook URL, and disconnect / reconnect. */
export function ConnectionPanel(props: ConnectionPanelProps) {
  const { inbox, canManage, provider, timeZone, busy, error, onDisconnect } = props;
  const { t, i18n } = useTranslation();
  const translate = useTranslateMessage();
  const text = useProviderText();
  const c = inbox.connection;
  const live = !inbox.archived;
  // What the channel reported about the account (a WhatsApp number's display number and name):
  // config entries that are not fields the admin typed.
  const typed = new Set(provider?.fields.map((f) => f.key));
  const reported = provider
    ? Object.entries(c.config ?? {}).filter(([k, v]) => !typed.has(k) && v !== '' && !EMAIL_INTERNAL_CONFIG.includes(k))
    : [];
  const secrets = provider?.fields.filter((f) => f.kind === 'secret' && !f.generated) ?? [];
  const registers = provider?.capabilities.webhookRegistration === true;
  return (
    <div className="flex flex-col gap-4">
      <SectionCard title={t('inboxes.connection.title')}>
        <dl className="grid grid-cols-[max-content_1fr] gap-x-4 gap-y-2">
          <dt className="text-muted-foreground">{t('inboxes.connection.channel')}</dt>
          <dd>{text.name(c.provider)}</dd>
          <dt className="text-muted-foreground">{t('inboxes.connection.status')}</dt>
          <dd>
            <StatusBadge inbox={inbox} />
          </dd>
          {canManage && c.externalId ? (
            <>
              <dt className="text-muted-foreground">{t('inboxes.connection.account')}</dt>
              <dd className="break-all">{c.externalId}</dd>
            </>
          ) : null}
          {canManage
            ? reported.map(([k, v]) => (
                <div key={k} className="contents">
                  <dt className="text-muted-foreground">{text.field(c.provider, k)}</dt>
                  <dd className="break-all">
                    <ReportedValue field={k} value={v} />
                  </dd>
                </div>
              ))
            : null}
          {canManage && c.credentialsSet ? (
            <>
              <dt className="text-muted-foreground">{t('inboxes.connection.credentials')}</dt>
              <dd>{t('inboxes.connection.credentialsSet')}</dd>
            </>
          ) : null}
        </dl>
        {c.status === 'active' && c.connectedAt ? (
          <p className="text-muted-foreground text-sm">
            {t('inboxes.connection.connectedAt', { date: formatDateTime(c.connectedAt, i18n.language, timeZone) })}
          </p>
        ) : null}
        {c.status === 'disconnected' && c.disconnectedAt ? (
          <p className="text-muted-foreground text-sm">
            {t('inboxes.connection.disconnectedAt', {
              date: formatDateTime(c.disconnectedAt, i18n.language, timeZone),
            })}
          </p>
        ) : null}
        {live && c.status === 'active' && c.credentialsState === 'invalid' ? (
          <FormError
            message={
              canManage ? t('inboxes.connection.credentialsInvalid') : t('inboxes.connection.credentialsInvalidAgent')
            }
          />
        ) : null}
        {!canManage ? <p className="text-muted-foreground">{t('inboxes.connection.adminOnly')}</p> : null}
      </SectionCard>

      {canManage && live && c.status === 'active' && !provider?.capabilities.email ? (
        <SectionCard title={t('inboxes.connection.webhook')}>
          <WebhookUrl url={c.webhookUrl} registered={registers} />
          {registers ? <Registration {...props} /> : null}
          {c.verifyToken ? (
            <CopyField
              value={c.verifyToken}
              label={t('inboxes.connection.verifyToken')}
              help={t('inboxes.connection.verifyTokenHelp')}
            />
          ) : null}
          <FormError message={translate(error)} />
          <div>
            <ConfirmDialog
              trigger={
                <Button type="button" variant="outline" disabled={busy}>
                  {t('inboxes.connection.disconnect')}
                </Button>
              }
              title={t('inboxes.connection.disconnectConfirm', { name: inbox.name })}
              description={t('inboxes.connection.disconnectDescription')}
              confirmLabel={t('inboxes.connection.yesDisconnect')}
              cancelLabel={t('inboxes.connection.cancel')}
              onConfirm={onDisconnect}
            />
          </div>
        </SectionCard>
      ) : null}

      {canManage && live && c.status === 'active' && props.oauth ? <OAuthSection {...props.oauth} /> : null}
      {canManage && live && c.status === 'active' && provider && secrets.length > 0 && !props.oauth ? (
        <ReplaceCredentialsForm {...props} provider={{ ...provider, fields: secrets }} />
      ) : null}
      {props.replaced ? <FormStatus>{t('inboxes.connection.credentialsReplaced')}</FormStatus> : null}

      {canManage && live && c.status === 'disconnected' && provider ? (
        <ReconnectForm {...props} provider={provider} />
      ) : null}
      {props.reconnected ? <FormStatus>{t('inboxes.connection.reconnected')}</FormStatus> : null}
    </div>
  );
}

/** A value the channel reported; a Telegram bot's username links to its chat. */
function ReportedValue({ field, value }: { field: string; value: string }) {
  const { t } = useTranslation();
  if (field !== 'bot_username' || !/^[A-Za-z0-9_]{5,32}$/.test(value)) return value;
  return (
    <a
      href={`https://t.me/${value}`}
      target="_blank"
      rel="noreferrer noopener"
      className="underline underline-offset-4"
      aria-label={`${t('inboxes.connection.openBot')}: @${value}`}
    >
      @{value}
    </a>
  );
}

/**
 * The URL of the webhook, read-only, with a button to copy it. For a channel where omni registers
 * it (spec 0021) there is nothing to paste, so the help says so.
 */
function WebhookUrl({ url, registered }: { url: string | null; registered: boolean }) {
  const { t } = useTranslation();
  if (!url) return <p className="text-muted-foreground">{t('inboxes.connection.webhookNone')}</p>;
  const help = registered ? t('inboxes.connection.webhookRegisteredHelp') : t('inboxes.connection.webhookHelp');
  return <CopyField value={url} label={t('inboxes.connection.webhook')} help={help} />;
}

/** Whether the channel accepted the webhook omni registered, and a button to register it again. */
function Registration({ inbox, timeZone, registering, registerError, onRegisterWebhook }: ConnectionPanelProps) {
  const { t, i18n } = useTranslation();
  const translate = useTranslateMessage();
  const reg = inbox.connection.webhookRegistration;
  const state = reg?.state ?? 'pending';
  let line: string;
  if (state === 'registered' && reg?.at) {
    line = t('inboxes.connection.registration.registered', {
      date: formatDateTime(reg.at, i18n.language, timeZone),
    });
  } else if (state === 'failed') {
    line = t(`inboxes.connection.registration.failed.${reg?.code ?? 'unavailable'}`);
  } else {
    line = t('inboxes.connection.registration.pending');
  }
  return (
    <div className="flex flex-col gap-2">
      <p className="font-medium text-sm">{t('inboxes.connection.registration.label')}</p>
      {state === 'registered' ? <p className="text-muted-foreground text-sm">{line}</p> : <FormError message={line} />}
      <FormError message={translate(registerError)} />
      {state !== 'registered' || registerError ? (
        <div>
          <Button type="button" variant="outline" disabled={registering} onClick={onRegisterWebhook}>
            {registering ? t('inboxes.connection.registration.retrying') : t('inboxes.connection.registration.retry')}
          </Button>
        </div>
      ) : null}
    </div>
  );
}

function ReconnectForm({
  inbox,
  provider,
  reconnecting,
  reconnectError,
  reconnectFieldErrors,
  onReconnect,
}: ConnectionPanelProps & { provider: Provider }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  // The account (config) is prefilled; the secrets are always typed again and forgotten after.
  const [values, setValues] = useState<Record<string, string>>(() => ({ ...inbox.connection.config }));
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const config: Record<string, string> = {};
    const credentials: Record<string, string> = {};
    for (const f of provider.fields) {
      // A generated secret is made again by omni; a generated config value (the widget's id) is kept.
      if (f.kind === 'secret') {
        if (!f.generated) credentials[f.key] = values[f.key] ?? '';
      } else config[f.key] = values[f.key] ?? '';
    }
    if (await onReconnect(config, credentials)) {
      setValues({ ...inbox.connection.config });
    }
  };
  return (
    <SectionCard title={t('inboxes.connection.reconnectTitle')}>
      <p className="text-muted-foreground text-sm">{t('inboxes.connection.reconnectHelp')}</p>
      <form onSubmit={(e) => void submit(e)} noValidate aria-label={t('inboxes.connection.reconnectTitle')}>
        <div className="flex flex-col gap-4">
          <ProviderFields
            provider={provider}
            values={values}
            onChange={(key, value) => setValues((v) => ({ ...v, [key]: value }))}
            errors={reconnectFieldErrors}
            idPrefix="reconnect"
            disabled={reconnecting}
          />
          <FormError message={translate(reconnectError)} />
          <div>
            <Button type="submit" disabled={reconnecting}>
              {reconnecting ? t('inboxes.connection.reconnecting') : t('inboxes.connection.reconnect')}
            </Button>
          </div>
        </div>
      </form>
    </SectionCard>
  );
}

/**
 * New secrets for the same account while the inbox stays active (spec 0020): what to do when the
 * provider rejected the token. The webhook URL and the verify token stay the same.
 */
function ReplaceCredentialsForm({
  provider,
  replacing,
  replaceError,
  replaceFieldErrors,
  onReplaceCredentials,
}: ConnectionPanelProps & { provider: Provider }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  // Secrets are never shown or kept: the form starts empty and forgets them after saving.
  const [values, setValues] = useState<Record<string, string>>({});
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (await onReplaceCredentials(values)) setValues({});
  };
  return (
    <SectionCard title={t('inboxes.connection.replaceTitle')}>
      <p className="text-muted-foreground text-sm">
        {provider.capabilities.email ? t('inboxes.connection.replaceHelpEmail') : t('inboxes.connection.replaceHelp')}
      </p>
      <form onSubmit={(e) => void submit(e)} noValidate aria-label={t('inboxes.connection.replaceTitle')}>
        <div className="flex flex-col gap-4">
          <ProviderFields
            provider={provider}
            values={values}
            onChange={(key, value) => setValues((v) => ({ ...v, [key]: value }))}
            errors={replaceFieldErrors}
            idPrefix="replace"
            disabled={replacing}
          />
          <FormError message={translate(replaceError)} />
          <div>
            <Button type="submit" disabled={replacing || Object.values(values).every((v) => v.trim() === '')}>
              {replacing ? t('inboxes.connection.replacing') : t('inboxes.connection.replace')}
            </Button>
          </div>
        </div>
      </form>
    </SectionCard>
  );
}

/** The provider a mailbox signed in with, and signing in again (spec 0044). */
function OAuthSection({ provider, pending, error, onReconnect }: NonNullable<ConnectionPanelProps['oauth']>) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  return (
    <SectionCard title={t(`inboxes.oauth.connectedWith.${provider}`)}>
      <p className="text-muted-foreground text-sm">{t('inboxes.oauth.reconnectHelp')}</p>
      <FormError message={translate(error)} />
      <div>
        <Button type="button" variant="outline" disabled={pending} onClick={onReconnect}>
          {pending ? t('inboxes.oauth.opening') : t(`inboxes.oauth.reconnect.${provider}`)}
        </Button>
      </div>
    </SectionCard>
  );
}
