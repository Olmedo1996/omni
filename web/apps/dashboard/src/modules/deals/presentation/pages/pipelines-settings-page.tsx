import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { SectionCard } from '@omni/ui/components/section-card';
import { SelectField } from '@omni/ui/components/select-field';
import { Skeleton } from '@omni/ui/components/skeleton';
import { TextField } from '@omni/ui/components/text-field';
import { ArrowDownIcon, ArrowUpIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { hasPermission, useActiveTenant } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import {
  CURRENCIES,
  isCurrency,
  MAX_STAGES,
  moveStage,
  type Pipeline,
  STAGE_NAME_MAX,
  type StageDraft,
  stagesProblem,
} from '../../domain/deal';
import { useCreatePipeline, usePipelines, useSetStages, useUpdatePipeline } from '../hooks/queries';
import { pipelineError } from '../view-models/labels';

loadLazyTexts();

/**
 * Settings → Ventas → Embudos (spec 0060 §9): the company's pipelines, a new one (it starts with
 * the default stages), and for each its name, currency, archive and its stages with their
 * probability, in order. For who has deals.manage.
 */
export function PipelinesSettingsPage() {
  const { t } = useTranslation();
  useDocumentTitle('deals.settings.title');
  const tenant = useActiveTenant().data;
  const canManage = hasPermission(tenant, 'deals.manage');
  const [showArchived, setShowArchived] = useState(false);
  const pipelines = usePipelines(true);
  const [selected, setSelected] = useState<string | null>(null);
  // The cards start over after each save (new stages get their ids): the notice lives here.
  const [saved, setSaved] = useState(false);
  const all = pipelines.data ?? [];
  const shown = all.filter((p) => showArchived || !p.archived);
  const current = all.find((p) => p.id === selected) ?? shown.find((p) => p.isDefault) ?? shown[0];

  return (
    <PageContainer>
      <PageHeader title={t('deals.settings.title')} description={t('deals.settings.description')} />
      {pipelines.isPending ? (
        <Skeleton className="h-40" />
      ) : pipelines.isError ? (
        <FormError message={t('deals.settings.loadError')} />
      ) : (
        <div className="flex flex-col gap-4">
          <div className="flex flex-wrap items-end gap-3">
            {shown.length > 0 && current ? (
              <div className="w-64">
                <SelectField
                  id="pipeline-pick"
                  label={t('deals.pipeline')}
                  value={current.id}
                  onValueChange={(v) => {
                    setSelected(v);
                    setSaved(false);
                  }}
                  options={shown.map((p) => ({
                    value: p.id,
                    label: p.archived ? `${p.name} (${t('deals.settings.archived')})` : p.name,
                  }))}
                />
              </div>
            ) : null}
            <CheckboxField
              id="pipeline-archived"
              label={t('deals.settings.showArchived')}
              checked={showArchived}
              onCheckedChange={setShowArchived}
            />
          </div>
          {saved ? <FormStatus>{t('deals.settings.saved')}</FormStatus> : null}
          {canManage ? (
            <NewPipeline
              onCreated={(p) => {
                setSelected(p.id);
                setSaved(false);
              }}
            />
          ) : null}
          {current ? (
            <>
              <PipelineDetails
                key={`d-${current.id}-${current.version}`}
                pipeline={current}
                canManage={canManage}
                onSaved={() => setSaved(true)}
              />
              <StagesEditor
                key={`s-${current.id}-${current.version}`}
                pipeline={current}
                canManage={canManage}
                onSaved={() => setSaved(true)}
              />
            </>
          ) : (
            <p className="text-muted-foreground">{t('deals.settings.empty')}</p>
          )}
        </div>
      )}
    </PageContainer>
  );
}

function CurrencyField({
  id,
  value,
  onChange,
  error,
  disabled,
}: {
  id: string;
  value: string;
  onChange: (v: string) => void;
  error?: string;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  const options = [...new Set([...CURRENCIES, value].filter(Boolean))].map((c) => ({ value: c, label: c }));
  return (
    <SelectField
      id={id}
      label={t('deals.settings.currency')}
      value={value}
      onValueChange={onChange}
      options={options}
      error={error}
      disabled={disabled}
    />
  );
}

function NewPipeline({ onCreated }: { onCreated: (p: Pipeline) => void }) {
  const { t } = useTranslation();
  const create = useCreatePipeline();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState('');
  const [currency, setCurrency] = useState('USD');
  const [problem, setProblem] = useState('');
  if (!open) {
    return (
      <Button type="button" variant="outline" className="self-start" onClick={() => setOpen(true)}>
        <PlusIcon aria-hidden="true" />
        {t('deals.settings.new')}
      </Button>
    );
  }
  return (
    <SectionCard title={t('deals.settings.new')}>
      <form
        noValidate
        className="grid gap-3 sm:grid-cols-2"
        onSubmit={(e) => {
          e.preventDefault();
          if (name.trim() === '') {
            setProblem(t('deals.settings.nameRequired'));
            return;
          }
          create.mutate(
            { name, currency },
            {
              onSuccess: (p) => {
                setOpen(false);
                setName('');
                onCreated(p);
              },
            },
          );
        }}
      >
        <TextField
          id="pipeline-new-name"
          label={t('deals.settings.name')}
          value={name}
          maxLength={80}
          autoFocus
          onChange={(e) => {
            setName(e.target.value);
            setProblem('');
          }}
          error={problem || undefined}
        />
        <CurrencyField id="pipeline-new-currency" value={currency} onChange={setCurrency} />
        <div className="sm:col-span-2">
          <FormError message={create.error ? pipelineError(t, create.error) : undefined} />
        </div>
        <div className="flex justify-end gap-2 sm:col-span-2">
          <Button type="button" variant="outline" onClick={() => setOpen(false)}>
            {t('deals.settings.cancel')}
          </Button>
          <Button type="submit" disabled={create.isPending}>
            {t('deals.settings.create')}
          </Button>
        </div>
      </form>
    </SectionCard>
  );
}

function PipelineDetails({
  pipeline,
  canManage,
  onSaved,
}: {
  pipeline: Pipeline;
  canManage: boolean;
  onSaved: () => void;
}) {
  const { t } = useTranslation();
  const update = useUpdatePipeline();
  const [name, setName] = useState(pipeline.name);
  const [currency, setCurrency] = useState(pipeline.currency);
  const [problem, setProblem] = useState('');
  const save = (archived: boolean) => {
    if (name.trim() === '') {
      setProblem(t('deals.settings.nameRequired'));
      return;
    }
    if (!isCurrency(currency)) {
      setProblem(t('deals.settings.currencyInvalid'));
      return;
    }
    update.mutate({ id: pipeline.id, name, currency, archived, version: pipeline.version }, { onSuccess: onSaved });
  };
  return (
    <SectionCard
      title={t('deals.settings.details')}
      description={
        <span className="flex flex-wrap gap-1">
          {pipeline.isDefault ? <Badge variant="secondary">{t('deals.settings.isDefault')}</Badge> : null}
          {pipeline.archived ? <Badge variant="outline">{t('deals.settings.archived')}</Badge> : null}
        </span>
      }
    >
      <form
        noValidate
        className="grid gap-3 sm:grid-cols-2"
        onSubmit={(e) => {
          e.preventDefault();
          save(pipeline.archived);
        }}
      >
        <fieldset disabled={!canManage} className="contents">
          <TextField
            id="pipeline-name"
            label={t('deals.settings.name')}
            value={name}
            maxLength={80}
            onChange={(e) => {
              setName(e.target.value);
              setProblem('');
            }}
            error={problem || undefined}
          />
          <CurrencyField id="pipeline-currency" value={currency} onChange={setCurrency} disabled={!canManage} />
        </fieldset>
        <div className="sm:col-span-2">
          <FormError message={update.error ? pipelineError(t, update.error) : undefined} />
        </div>
        {canManage ? (
          <div className="flex flex-wrap justify-between gap-2 sm:col-span-2">
            {pipeline.archived ? (
              <Button type="button" variant="outline" onClick={() => save(false)} disabled={update.isPending}>
                {t('deals.settings.unarchive')}
              </Button>
            ) : (
              <ConfirmDialog
                trigger={
                  <Button type="button" variant="ghost" className="text-destructive">
                    {t('deals.settings.archive')}
                  </Button>
                }
                title={t('deals.settings.archiveTitle', { name: pipeline.name })}
                description={t('deals.settings.archiveDescription')}
                confirmLabel={t('deals.settings.archive')}
                cancelLabel={t('deals.settings.cancel')}
                onConfirm={() => save(true)}
              />
            )}
            <Button type="submit" disabled={update.isPending}>
              {t('deals.settings.save')}
            </Button>
          </div>
        ) : null}
      </form>
    </SectionCard>
  );
}

/** The stages of a pipeline: rename, probability, add, remove and order the open ones. */
function StagesEditor({
  pipeline,
  canManage,
  onSaved,
}: {
  pipeline: Pipeline;
  canManage: boolean;
  onSaved: () => void;
}) {
  const { t } = useTranslation();
  const save = useSetStages();
  const [stages, setStages] = useState<StageDraft[]>(() =>
    pipeline.stages.map((s) => ({ id: s.id, name: s.name, kind: s.kind, probability: s.probability })),
  );
  const [problem, setProblem] = useState<ReturnType<typeof stagesProblem>>(null);
  const change = (i: number, patch: Partial<StageDraft>) => {
    setStages((list) => list.map((s, j) => (j === i ? { ...s, ...patch } : s)));
    setProblem(null);
  };
  const add = () => {
    setStages((list) => {
      const open = list.filter((s) => s.kind === 'open');
      const closing = list.filter((s) => s.kind !== 'open');
      return [...open, { name: t('deals.settings.newStage'), kind: 'open', probability: 50 }, ...closing];
    });
    setProblem(null);
  };
  const openCount = stages.filter((s) => s.kind === 'open').length;

  return (
    <SectionCard title={t('deals.settings.stages')} description={t('deals.settings.stagesHint')}>
      <form
        noValidate
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          const p = stagesProblem(stages);
          setProblem(p);
          if (!p) save.mutate({ id: pipeline.id, stages, version: pipeline.version }, { onSuccess: onSaved });
        }}
      >
        <ol className="flex flex-col gap-2">
          {stages.map((s, i) => (
            <li
              key={s.id ?? `new-${i}`}
              className="flex flex-wrap items-end gap-2 rounded-lg border p-2"
              data-testid="stage-row"
            >
              <div className="min-w-48 flex-1">
                <TextField
                  id={`stage-name-${i}`}
                  label={t('deals.settings.stageName', { n: i + 1 })}
                  value={s.name}
                  maxLength={STAGE_NAME_MAX}
                  disabled={!canManage}
                  onChange={(e) => change(i, { name: e.target.value })}
                />
              </div>
              {s.kind === 'open' ? (
                <div className="w-32">
                  <TextField
                    id={`stage-probability-${i}`}
                    type="number"
                    min={0}
                    max={100}
                    label={t('deals.settings.probability', { stage: s.name || i + 1 })}
                    value={String(s.probability)}
                    disabled={!canManage}
                    onChange={(e) => change(i, { probability: Number(e.target.value) })}
                  />
                </div>
              ) : (
                <Badge variant={s.kind === 'won' ? 'default' : 'destructive'} className="mb-2">
                  {t(`deals.settings.kinds.${s.kind}`)}
                </Badge>
              )}
              {canManage && s.kind === 'open' ? (
                <div className="mb-0.5 flex gap-1">
                  <Button
                    type="button"
                    size="icon-sm"
                    variant="ghost"
                    aria-label={t('deals.settings.up', { stage: s.name })}
                    disabled={i === 0}
                    onClick={() => setStages((list) => moveStage(list, i, -1))}
                  >
                    <ArrowUpIcon aria-hidden="true" />
                  </Button>
                  <Button
                    type="button"
                    size="icon-sm"
                    variant="ghost"
                    aria-label={t('deals.settings.down', { stage: s.name })}
                    disabled={i >= openCount - 1}
                    onClick={() => setStages((list) => moveStage(list, i, 1))}
                  >
                    <ArrowDownIcon aria-hidden="true" />
                  </Button>
                  <Button
                    type="button"
                    size="icon-sm"
                    variant="ghost"
                    aria-label={t('deals.settings.removeStage', { stage: s.name })}
                    disabled={openCount <= 1}
                    onClick={() => setStages((list) => list.filter((_, j) => j !== i))}
                  >
                    <Trash2Icon aria-hidden="true" />
                  </Button>
                </div>
              ) : null}
            </li>
          ))}
        </ol>
        <FormError
          message={
            problem ? t(`deals.settings.problems.${problem}`) : save.error ? pipelineError(t, save.error) : undefined
          }
        />
        {canManage ? (
          <div className="flex flex-wrap justify-between gap-2">
            <Button type="button" variant="outline" onClick={add} disabled={stages.length >= MAX_STAGES}>
              <PlusIcon aria-hidden="true" />
              {t('deals.settings.addStage')}
            </Button>
            <Button type="submit" disabled={save.isPending}>
              {t('deals.settings.saveStages')}
            </Button>
          </div>
        ) : null}
      </form>
    </SectionCard>
  );
}
