import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { FormError } from '@omni/ui/components/form-alert';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import {
  needsKey,
  needsUrl,
  PROVIDER_KINDS,
  type Provider,
  type ProviderFields,
  type ProviderKind,
  showsUrl,
} from '../../domain/ai';

/** Adds or edits a provider (spec 0040 §9). The key is typed, never shown back. */
export function ProviderForm({
  initial,
  busy,
  error,
  serverErrors = {},
  onSubmit,
  onCancel,
}: {
  initial?: Provider;
  busy: boolean;
  error?: string;
  serverErrors?: Record<string, string>;
  onSubmit: (fields: ProviderFields) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const [kind, setKind] = useState<ProviderKind>(initial?.kind ?? 'openai');
  const [name, setName] = useState(initial?.name ?? '');
  const [baseUrl, setBaseUrl] = useState(initial?.baseUrl ?? '');
  const [apiKey, setApiKey] = useState('');
  const [removeKey, setRemoveKey] = useState(false);
  const [checked, setChecked] = useState(false);
  const urlShown = showsUrl(kind) || baseUrl !== '';
  const nameError = checked && name.trim() === '' ? t('common.fieldErrors.required') : serverErrors.name;
  const urlError =
    checked && needsUrl(kind) && baseUrl.trim() === '' ? t('common.fieldErrors.required') : serverErrors.base_url;
  const keyRequired = needsKey(kind) && !(initial?.hasKey && !removeKey);
  const keyError =
    checked && keyRequired && apiKey.trim() === '' ? t('common.fieldErrors.required') : serverErrors.api_key;

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setChecked(true);
    if (name.trim() === '' || (needsUrl(kind) && baseUrl.trim() === '') || (keyRequired && apiKey.trim() === ''))
      return;
    const fields: ProviderFields = { kind, name: name.trim(), baseUrl: baseUrl.trim() };
    if (apiKey.trim() !== '') fields.apiKey = apiKey.trim();
    else if (removeKey) fields.apiKey = '';
    onSubmit(fields);
  };

  return (
    <form className="flex flex-col gap-4" onSubmit={submit} noValidate>
      <SelectField
        id="ai-provider-kind"
        label={t('ai.providers.kind')}
        value={kind}
        disabled={initial !== undefined}
        onValueChange={(v) => setKind(v as ProviderKind)}
        options={PROVIDER_KINDS.map((k) => ({ value: k, label: t(`ai.kinds.${k}`) }))}
      />
      <TextField
        id="ai-provider-name"
        label={t('ai.providers.name')}
        placeholder={t('ai.providers.namePlaceholder')}
        value={name}
        maxLength={60}
        onChange={(e) => setName(e.target.value)}
        error={nameError}
      />
      {urlShown ? (
        <TextField
          id="ai-provider-url"
          type="url"
          label={t('ai.providers.baseUrl')}
          hint={t('ai.providers.baseUrlHint')}
          value={baseUrl}
          maxLength={300}
          onChange={(e) => setBaseUrl(e.target.value)}
          error={urlError}
        />
      ) : null}
      {needsKey(kind) || initial?.hasKey ? (
        <TextField
          id="ai-provider-key"
          type="password"
          autoComplete="off"
          label={t('ai.providers.apiKey')}
          hint={
            initial?.hasKey ? t('ai.providers.apiKeyKeep', { last4: initial.keyLast4 }) : t('ai.providers.apiKeyHint')
          }
          value={apiKey}
          maxLength={500}
          onChange={(e) => setApiKey(e.target.value)}
          error={keyError}
        />
      ) : null}
      {initial?.hasKey && !needsKey(kind) ? (
        <CheckboxField
          id="ai-provider-remove-key"
          label={t('ai.providers.removeKey')}
          checked={removeKey}
          onCheckedChange={setRemoveKey}
        />
      ) : null}
      {error ? <FormError message={error} /> : null}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onCancel}>
          {t('ai.cancel')}
        </Button>
        <Button type="submit" disabled={busy}>
          {t('ai.save')}
        </Button>
      </div>
    </form>
  );
}
