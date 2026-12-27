import { FieldGroup } from '@omni/ui/components/field';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useTranslateMessage } from '@/shared/i18n/message';

import {
  MAIL_PRESETS,
  MAIL_SECURITIES,
  type MailPresetKey,
  presetForAddress,
  presetOf,
  presetValues,
} from '../../domain/email';

export interface EmailFieldsProps {
  values: Record<string, string>;
  onChange: (key: string, value: string) => void;
  /** Server field errors: `config.<key>` and `credentials.<key>`. */
  errors: Record<string, string>;
  idPrefix: string;
  disabled?: boolean;
}

/**
 * The mailbox form (spec 0035): a provider preset fills the servers, so most people type only
 * the address and an app password; the servers stay editable under "Servidores".
 */
export function EmailFields({ values, onChange, errors, idPrefix, disabled }: EmailFieldsProps) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const [preset, setPreset] = useState<MailPresetKey>(() => (values.imap_host ? presetOf(values) : 'gmail'));
  // A new form starts with the servers of the preset (once, on mount).
  const seeded = useRef(Boolean(values.imap_host));
  useEffect(() => {
    if (seeded.current) return;
    seeded.current = true;
    for (const [k, v] of Object.entries(presetValues(preset))) onChange(k, v);
  }, [preset, onChange]);
  const choose = (key: MailPresetKey) => {
    setPreset(key);
    for (const [k, v] of Object.entries(presetValues(key))) onChange(k, v);
  };
  const err = (key: string, secret = false) => translate(errors[`${secret ? 'credentials' : 'config'}.${key}`]);
  const text = (key: string, label: string, extra?: Partial<Parameters<typeof TextField>[0]>) => (
    <TextField
      id={`${idPrefix}-${key}`}
      name={key}
      label={label}
      autoComplete="off"
      autoCapitalize="none"
      spellCheck={false}
      disabled={disabled}
      value={values[key] ?? ''}
      onChange={(e) => onChange(key, e.target.value)}
      error={err(key)}
      {...extra}
    />
  );
  const security = (key: string, label: string) => (
    <SelectField
      id={`${idPrefix}-${key}`}
      label={label}
      disabled={disabled}
      value={values[key] ?? ''}
      onValueChange={(v) => onChange(key, v)}
      error={err(key)}
      options={MAIL_SECURITIES.map((s) => ({ value: s, label: t(`inboxes.email.security.${s}`) }))}
    />
  );
  // Errors in the servers open the section, so they are never hidden.
  const serverError = Object.keys(errors).some((k) => /^config\.(imap|smtp)_/.test(k));
  return (
    <FieldGroup grid>
      <SelectField
        id={`${idPrefix}-preset`}
        label={t('inboxes.email.preset')}
        disabled={disabled}
        value={preset}
        onValueChange={(v) => choose(v as MailPresetKey)}
        options={MAIL_PRESETS.map((p) => ({ value: p.key, label: t(`inboxes.email.presets.${p.key}`) }))}
      />
      {text('address', t('inboxes.providers.email.fields.address'), {
        type: 'email',
        required: true,
        hint: t('inboxes.email.addressHint'),
        onBlur: () => {
          const guess = presetForAddress(values.address ?? '');
          if (guess && guess !== preset && preset !== 'other') choose(guess);
        },
      })}
      <TextField
        id={`${idPrefix}-imap_password`}
        name="imap_password"
        label={t('inboxes.providers.email.fields.imap_password')}
        type="password"
        autoComplete="new-password"
        required
        disabled={disabled}
        value={values.imap_password ?? ''}
        onChange={(e) => onChange('imap_password', e.target.value)}
        hint={[t(`inboxes.email.passwordHints.${preset}`), t('inboxes.wizard.account.secretHint')].join(' ')}
        error={err('imap_password', true)}
      />
      <SelectField
        id={`${idPrefix}-import_days`}
        label={t('inboxes.providers.email.fields.import_days')}
        disabled={disabled}
        value={values.import_days || '0'}
        onValueChange={(v) => onChange('import_days', v)}
        error={err('import_days')}
        options={(['0', '7'] as const).map((d) => ({ value: d, label: t(`inboxes.email.importDays.${d}`) }))}
      />
      <details open={serverError || preset === 'other'} className="rounded-md border p-3">
        <summary className="cursor-pointer font-medium">{t('inboxes.email.servers')}</summary>
        <FieldGroup grid className="mt-3">
          <p className="text-muted-foreground text-sm">{t('inboxes.email.serversHint')}</p>
          {text('imap_host', t('inboxes.providers.email.fields.imap_host'), { required: true })}
          {text('imap_port', t('inboxes.providers.email.fields.imap_port'), { inputMode: 'numeric', required: true })}
          {security('imap_security', t('inboxes.providers.email.fields.imap_security'))}
          {text('imap_username', t('inboxes.providers.email.fields.imap_username'), {
            hint: t('inboxes.email.usernameHint'),
          })}
          {text('smtp_host', t('inboxes.providers.email.fields.smtp_host'), { required: true })}
          {text('smtp_port', t('inboxes.providers.email.fields.smtp_port'), { inputMode: 'numeric', required: true })}
          {security('smtp_security', t('inboxes.providers.email.fields.smtp_security'))}
          {text('smtp_username', t('inboxes.providers.email.fields.smtp_username'), {
            hint: t('inboxes.email.smtpUsernameHint'),
          })}
          <TextField
            id={`${idPrefix}-smtp_password`}
            name="smtp_password"
            label={t('inboxes.providers.email.fields.smtp_password')}
            type="password"
            autoComplete="new-password"
            disabled={disabled}
            value={values.smtp_password ?? ''}
            onChange={(e) => onChange('smtp_password', e.target.value)}
            hint={t('inboxes.email.smtpPasswordHint')}
            error={err('smtp_password', true)}
          />
        </FieldGroup>
      </details>
    </FieldGroup>
  );
}
