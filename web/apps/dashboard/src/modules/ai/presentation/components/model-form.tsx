import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import {
  type Model,
  type ModelFields,
  makesEmbeddings,
  type Provider,
  type Purpose,
  parsePrice,
} from '../../domain/ai';

/** Adds a model of a provider with its prices, or changes its name and prices (spec 0040 §9). */
export function ModelForm({
  initial,
  providers,
  busy,
  error,
  serverErrors = {},
  onSubmit,
  onCancel,
}: {
  initial?: Model;
  providers: readonly Provider[];
  busy: boolean;
  error?: string;
  serverErrors?: Record<string, string>;
  onSubmit: (fields: ModelFields) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const [providerId, setProviderId] = useState(initial?.providerId ?? providers[0]?.id ?? '');
  const [purpose, setPurpose] = useState<Purpose>(initial?.purpose ?? 'chat');
  const [model, setModel] = useState(initial?.model ?? '');
  const [input, setInput] = useState(initial ? String(initial.inputPrice) : '');
  const [output, setOutput] = useState(initial ? String(initial.outputPrice) : '');
  const [checked, setChecked] = useState(false);
  const provider = providers.find((p) => p.id === providerId);
  const embeddingsOk = provider ? makesEmbeddings(provider.kind) : true;
  const inputPrice = parsePrice(input);
  const outputPrice = parsePrice(output);
  const modelError = checked && model.trim() === '' ? t('common.fieldErrors.required') : serverErrors.model;
  const purposeError = purpose === 'embedding' && !embeddingsOk ? t('ai.models.noEmbeddings') : serverErrors.purpose;
  const inputError = inputPrice === null ? t('ai.models.priceInvalid') : serverErrors.input_price_per_mtok;
  const outputError = outputPrice === null ? t('ai.models.priceInvalid') : serverErrors.output_price_per_mtok;

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setChecked(true);
    if (model.trim() === '' || inputPrice === null || outputPrice === null || purposeError || providerId === '') return;
    onSubmit({ providerId, model: model.trim(), purpose, inputPrice, outputPrice });
  };

  return (
    <form className="flex flex-col gap-4" onSubmit={submit} noValidate>
      <SelectField
        id="ai-model-provider"
        label={t('ai.models.provider')}
        value={providerId}
        disabled={initial !== undefined}
        onValueChange={setProviderId}
        options={providers.map((p) => ({ value: p.id, label: p.name }))}
      />
      <TextField
        id="ai-model-name"
        label={t('ai.models.model')}
        placeholder={t('ai.models.modelPlaceholder')}
        value={model}
        maxLength={120}
        onChange={(e) => setModel(e.target.value)}
        error={modelError}
      />
      <SelectField
        id="ai-model-purpose"
        label={t('ai.models.purpose')}
        value={purpose}
        disabled={initial !== undefined}
        onValueChange={(v) => setPurpose(v as Purpose)}
        options={[
          { value: 'chat', label: t('ai.models.purposes.chat') },
          { value: 'embedding', label: t('ai.models.purposes.embedding') },
        ]}
        error={purposeError}
      />
      <div className="grid gap-4 sm:grid-cols-2">
        <TextField
          id="ai-model-input"
          inputMode="decimal"
          label={t('ai.models.inputPrice')}
          value={input}
          onChange={(e) => setInput(e.target.value)}
          error={inputError}
        />
        <TextField
          id="ai-model-output"
          inputMode="decimal"
          label={t('ai.models.outputPrice')}
          value={output}
          onChange={(e) => setOutput(e.target.value)}
          error={outputError}
        />
      </div>
      <p className="text-xs text-muted-foreground">{t('ai.models.pricesHint')}</p>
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
