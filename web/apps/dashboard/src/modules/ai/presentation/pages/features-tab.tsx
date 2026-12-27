import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { SectionCard } from '@omni/ui/components/section-card';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { budgetShare, FEATURES, type Feature, parseBudget, purposeOf, type Settings } from '../../domain/ai';
import { useSaveSettings } from '../hooks/mutations';
import { useAiModels, useAiProviders, useAiSettings, useAiSummary } from '../hooks/queries';
import { monthName, usd } from '../view-models/format';
import { errorText } from '../view-models/messages';
import { Loading } from './loading';

const NONE = 'none';

/** Which model each feature uses, the monthly budget and the daily cap (spec 0040 §9). */
export function FeaturesTab() {
  const { t } = useTranslation();
  const settings = useAiSettings();
  if (settings.isPending) return <Loading />;
  if (settings.isError) {
    return (
      <div role="alert" className="flex flex-col items-start gap-2 text-sm">
        {t('ai.loadError')}
        <Button type="button" size="sm" variant="outline" onClick={() => void settings.refetch()}>
          {t('common.retry')}
        </Button>
      </div>
    );
  }
  // The form keeps what is typed; the version of each save is the one last read.
  return <FeaturesForm initial={settings.data} version={settings.data.version} />;
}

function FeaturesForm({ initial, version }: { initial: Settings; version: number }) {
  const { t, i18n } = useTranslation();
  const models = useAiModels().data ?? [];
  const providers = useAiProviders().data ?? [];
  const summary = useAiSummary().data;
  const save = useSaveSettings();
  const [enabled, setEnabled] = useState(initial.enabled);
  const [picked, setPicked] = useState<Partial<Record<Feature, string>>>(initial.models);
  const [budget, setBudget] = useState(initial.monthlyBudgetUsd === null ? '' : String(initial.monthlyBudgetUsd));
  const [daily, setDaily] = useState(String(initial.dailyCallsPerUser));
  const [autoTranscribe, setAutoTranscribe] = useState(initial.autoTranscribe);
  const [autoReadImages, setAutoReadImages] = useState(initial.autoReadImages);
  const [autoTone, setAutoTone] = useState(initial.autoTone);
  const [toneRaises, setToneRaises] = useState(initial.toneRaisesPriority);
  // Without a model of its own the tone uses the classification one, then that of replies.
  const toneModel = picked.tone ?? picked.classify ?? picked.reply;
  const [notice, setNotice] = useState('');
  const budgetValue = parseBudget(budget);
  const dailyValue = /^\d{1,6}$/.test(daily.trim()) && Number(daily) <= 100_000 ? Number(daily) : null;
  const providerName = (id: string) => providers.find((p) => p.id === id)?.name ?? '';

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (budgetValue === undefined || dailyValue === null) return;
    save.mutate(
      {
        enabled,
        models: picked,
        monthlyBudgetUsd: budgetValue,
        dailyCallsPerUser: dailyValue,
        autoTranscribe,
        autoReadImages,
        autoTone,
        toneRaisesPriority: toneRaises,
        version,
      },
      { onSuccess: () => setNotice(t('ai.saved')) },
    );
  };

  const spent = summary?.spentUsd ?? 0;
  const share = budgetShare(spent, budgetValue ?? null);
  const month = summary ? monthName(summary.month, i18n.language) : '';

  return (
    <form className="flex flex-col gap-6" onSubmit={submit} noValidate>
      <CheckboxField id="ai-enabled" label={t('ai.features.enabled')} checked={enabled} onCheckedChange={setEnabled} />
      <p className="-mt-4 text-xs text-muted-foreground">{t('ai.features.enabledHint')}</p>
      <SectionCard title={t('ai.features.models')}>
        <div className="flex flex-col gap-4">
          {FEATURES.map((f) => {
            const options = models
              .filter((m) => m.purpose === purposeOf(f) && (f !== 'vision' || m.vision))
              .map((m) => ({ value: m.id, label: `${m.model} · ${providerName(m.providerId)}` }));
            return (
              <div key={f} className="flex flex-col gap-1">
                <SelectField
                  id={`ai-feature-${f}`}
                  label={t(`ai.features.names.${f}`)}
                  value={picked[f] ?? NONE}
                  onValueChange={(v) => setPicked((p) => ({ ...p, [f]: v === NONE ? undefined : v }))}
                  options={[{ value: NONE, label: t('ai.features.none') }, ...options]}
                />
                <p className="text-xs text-muted-foreground">{t(`ai.features.hints.${f}`)}</p>
                {f === 'transcription' && picked.transcription ? (
                  <div className="mt-1 flex flex-col gap-1">
                    <CheckboxField
                      id="ai-auto-transcribe"
                      label={t('ai.features.autoTranscribe')}
                      checked={autoTranscribe}
                      onCheckedChange={setAutoTranscribe}
                    />
                    <p className="text-xs text-muted-foreground">{t('ai.features.autoTranscribeHint')}</p>
                  </div>
                ) : null}
                {f === 'tone' && toneModel ? (
                  <div className="mt-1 flex flex-col gap-1">
                    <CheckboxField
                      id="ai-auto-tone"
                      label={t('ai.features.autoTone')}
                      checked={autoTone}
                      onCheckedChange={setAutoTone}
                    />
                    <p className="text-xs text-muted-foreground">{t('ai.features.autoToneHint')}</p>
                    {autoTone ? (
                      <>
                        <CheckboxField
                          id="ai-tone-priority"
                          label={t('ai.features.toneRaisesPriority')}
                          checked={toneRaises}
                          onCheckedChange={setToneRaises}
                        />
                        <p className="text-xs text-muted-foreground">{t('ai.features.toneRaisesPriorityHint')}</p>
                      </>
                    ) : null}
                  </div>
                ) : null}
                {f === 'vision' && picked.vision ? (
                  <div className="mt-1 flex flex-col gap-1">
                    <CheckboxField
                      id="ai-auto-read-images"
                      label={t('ai.features.autoReadImages')}
                      checked={autoReadImages}
                      onCheckedChange={setAutoReadImages}
                    />
                    <p className="text-xs text-muted-foreground">{t('ai.features.autoReadImagesHint')}</p>
                  </div>
                ) : null}
              </div>
            );
          })}
        </div>
      </SectionCard>
      <SectionCard title={t('ai.features.budget')}>
        <div className="flex flex-col gap-4">
          <TextField
            id="ai-budget"
            inputMode="decimal"
            label={t('ai.features.budget')}
            hint={t('ai.features.budgetHint')}
            value={budget}
            onChange={(e) => setBudget(e.target.value)}
            error={budgetValue === undefined ? t('ai.features.budgetInvalid') : undefined}
          />
          {summary ? (
            <div className="flex flex-col gap-1">
              <p className="text-sm tabular-nums">
                {budgetValue === null || budgetValue === undefined
                  ? t('ai.features.spentNoBudget', { month, spent: usd(spent, i18n.language) })
                  : t('ai.features.spent', {
                      month,
                      spent: usd(spent, i18n.language),
                      budget: usd(budgetValue, i18n.language),
                    })}
              </p>
              {share !== null ? (
                <div
                  className="h-2 w-full overflow-hidden rounded-full bg-muted"
                  role="progressbar"
                  aria-valuemin={0}
                  aria-valuemax={100}
                  aria-valuenow={Math.min(100, Math.round(share * 100))}
                  aria-label={t('ai.features.budget')}
                >
                  <div
                    className={
                      share >= 1 ? 'h-full bg-destructive' : share >= 0.8 ? 'h-full bg-warning' : 'h-full bg-primary'
                    }
                    style={{ width: `${Math.min(100, share * 100)}%` }}
                  />
                </div>
              ) : null}
            </div>
          ) : null}
          <TextField
            id="ai-daily"
            inputMode="numeric"
            label={t('ai.features.daily')}
            hint={t('ai.features.dailyHint')}
            value={daily}
            onChange={(e) => setDaily(e.target.value)}
            error={dailyValue === null ? t('ai.features.dailyInvalid') : undefined}
          />
        </div>
      </SectionCard>
      {save.error ? <FormError message={errorText(t, save.error)} /> : null}
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      <div className="flex justify-end">
        <Button type="submit" disabled={save.isPending}>
          {t('ai.save')}
        </Button>
      </div>
    </form>
  );
}
