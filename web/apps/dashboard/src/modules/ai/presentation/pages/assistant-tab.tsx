import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { Label } from '@omni/ui/components/label';
import { SectionCard } from '@omni/ui/components/section-card';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import {
  ACTION_LIMITS,
  ASSISTANT_LIMITS,
  type Assistant,
  type AssistantActions,
  type AssistantTestResult,
  type AssistantTestTurn,
  actionProblems,
  assistantProblems,
  MEMORY_SOURCES,
  type MemorySource,
  withTurn,
} from '../../domain/ai';
import { useSaveAssistant, useTestAssistant } from '../hooks/mutations';
import {
  useActionChoices,
  useAiAssistant,
  useAiModels,
  useAiProviders,
  useContactAttributeChoices,
} from '../hooks/queries';
import { usd } from '../view-models/format';
import { errorText } from '../view-models/messages';
import { Loading } from './loading';

const REPLY_MODEL = 'reply';

/** The assistant that answers customers when a rule hands it a conversation (spec 0048 §9). */
export function AssistantTab() {
  const { t } = useTranslation();
  const assistant = useAiAssistant();
  if (assistant.isPending) return <Loading />;
  if (assistant.isError) {
    return (
      <div role="alert" className="flex flex-col items-start gap-2 text-sm">
        {t('ai.loadError')}
        <Button type="button" size="sm" variant="outline" onClick={() => void assistant.refetch()}>
          {t('common.retry')}
        </Button>
      </div>
    );
  }
  // The form keeps what is typed; each save goes at the version last read.
  return <AssistantForm initial={assistant.data} version={assistant.data.version} />;
}

function AssistantForm({ initial, version }: { initial: Assistant; version: number }) {
  const { t } = useTranslation();
  const models = useAiModels().data ?? [];
  const providers = useAiProviders().data ?? [];
  const save = useSaveAssistant();
  const [form, setForm] = useState<Assistant>(initial);
  const [notice, setNotice] = useState('');
  const problems = [...assistantProblems(form), ...actionProblems(form.actions)];
  const set = <K extends keyof Assistant>(k: K, v: Assistant[K]) => {
    setNotice('');
    setForm((f) => ({ ...f, [k]: v }));
  };
  const providerName = (id: string) => providers.find((p) => p.id === id)?.name ?? '';
  const options = [
    { value: REPLY_MODEL, label: t('ai.assistant.replyModel') },
    ...models
      .filter((m) => m.purpose === 'chat')
      .map((m) => ({ value: m.id, label: `${m.model} · ${providerName(m.providerId)}` })),
  ];

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (problems.length > 0) return;
    save.mutate({ ...form, version }, { onSuccess: () => setNotice(t('ai.saved')) });
  };

  return (
    <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,22rem)]">
      <form className="flex flex-col gap-6" onSubmit={submit} noValidate aria-label={t('ai.assistant.title')}>
        <p className="text-sm text-muted-foreground">{t('ai.assistant.intro')}</p>
        <CheckboxField
          id="assistant-enabled"
          label={t('ai.assistant.enabled')}
          checked={form.enabled}
          onCheckedChange={(v) => set('enabled', v)}
        />
        <p className="-mt-4 text-xs text-muted-foreground">{t('ai.assistant.enabledHint')}</p>
        <SectionCard title={t('ai.assistant.voice')}>
          <div className="flex flex-col gap-4">
            <TextField
              id="assistant-name"
              label={t('ai.assistant.name')}
              hint={t('ai.assistant.nameHint')}
              maxLength={ASSISTANT_LIMITS.name}
              value={form.name}
              onChange={(e) => set('name', e.target.value)}
              error={problems.includes('name') ? t('ai.assistant.nameInvalid') : undefined}
            />
            <LongText
              id="assistant-guidelines"
              label={t('ai.assistant.guidelines')}
              hint={t('ai.assistant.guidelinesHint')}
              value={form.guidelines}
              max={ASSISTANT_LIMITS.rules}
              onChange={(v) => set('guidelines', v)}
            />
            <LongText
              id="assistant-guardrails"
              label={t('ai.assistant.guardrails')}
              hint={t('ai.assistant.guardrailsHint')}
              value={form.guardrails}
              max={ASSISTANT_LIMITS.rules}
              onChange={(v) => set('guardrails', v)}
            />
          </div>
        </SectionCard>
        <SectionCard title={t('ai.assistant.handoff')}>
          <div className="flex flex-col gap-4">
            <LongText
              id="assistant-handoff"
              label={t('ai.assistant.handoffMessage')}
              hint={t('ai.assistant.handoffHint')}
              value={form.handoffMessage}
              max={ASSISTANT_LIMITS.handoff}
              onChange={(v) => set('handoffMessage', v)}
              error={problems.includes('handoffMessage') ? t('ai.assistant.handoffInvalid') : undefined}
            />
            <TextField
              id="assistant-max"
              inputMode="numeric"
              label={t('ai.assistant.maxReplies')}
              hint={t('ai.assistant.maxRepliesHint')}
              value={String(form.maxReplies)}
              onChange={(e) => set('maxReplies', /^\d{1,2}$/.test(e.target.value) ? Number(e.target.value) : 0)}
              error={problems.includes('maxReplies') ? t('ai.assistant.maxRepliesInvalid') : undefined}
            />
            <SelectField
              id="assistant-model"
              label={t('ai.assistant.model')}
              value={form.modelId ?? REPLY_MODEL}
              onValueChange={(v) => set('modelId', v === REPLY_MODEL ? null : v)}
              options={options}
            />
          </div>
        </SectionCard>
        <MemorySettings form={form} set={set} />
        <ActionSettings actions={form.actions} onChange={(a) => set('actions', a)} />
        {save.error ? <FormError message={errorText(t, save.error)} /> : null}
        {notice ? <FormStatus>{notice}</FormStatus> : null}
        <div className="flex justify-end">
          <Button type="submit" disabled={save.isPending || problems.length > 0}>
            {t('ai.save')}
          </Button>
        </div>
      </form>
      <TestChat assistant={form} disabled={problems.length > 0} />
    </div>
  );
}

/** What the AI remembers of customers (spec 0064 §9), saved with the rest of the assistant. */
function MemorySettings({
  form,
  set,
}: {
  form: Assistant;
  set: <K extends keyof Assistant>(k: K, v: Assistant[K]) => void;
}) {
  const { t } = useTranslation();
  const choices = useContactAttributeChoices().data ?? [];
  const picked = new Set(form.contactAttributes);
  const full = picked.size >= ASSISTANT_LIMITS.contactAttributes;
  // A key whose attribute was deleted stays saved until unticked; it is not shown.
  const toggle = (key: string, on: boolean) =>
    set('contactAttributes', on ? [...form.contactAttributes, key] : form.contactAttributes.filter((k) => k !== key));
  return (
    <SectionCard title={t('ai.assistant.memory')}>
      <div className="flex flex-col gap-4">
        <p className="text-xs text-muted-foreground">{t('ai.assistant.memoryIntro')}</p>
        <SelectField
          id="assistant-memory-source"
          label={t('ai.assistant.memorySource')}
          value={form.memorySource}
          onValueChange={(v) => set('memorySource', v as MemorySource)}
          options={MEMORY_SOURCES.map((v) => ({ value: v, label: t(`ai.assistant.memorySources.${v}`) }))}
        />
        <LongText
          id="assistant-memory-avoid"
          label={t('ai.assistant.memoryAvoid')}
          hint={t('ai.assistant.memoryAvoidHint')}
          value={form.memoryAvoid}
          max={ASSISTANT_LIMITS.memoryAvoid}
          onChange={(v) => set('memoryAvoid', v)}
        />
        <fieldset className="flex flex-col gap-2">
          <legend className="mb-1 text-sm font-medium">{t('ai.assistant.contactAttributes')}</legend>
          <p className="text-xs text-muted-foreground">{t('ai.assistant.contactAttributesHint')}</p>
          {choices.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t('ai.assistant.noContactAttributes')}</p>
          ) : (
            choices.map((c) => (
              <CheckboxField
                key={c.key}
                id={`assistant-attr-${c.key}`}
                label={c.name}
                checked={picked.has(c.key)}
                disabled={full && !picked.has(c.key)}
                onCheckedChange={(v) => toggle(c.key, v)}
              />
            ))
          )}
          {full ? <p className="text-xs text-muted-foreground">{t('ai.assistant.tooManyAttributes')}</p> : null}
        </fieldset>
      </div>
    </SectionCard>
  );
}

/** What the assistant may do besides answering (spec 0064 §9); omni checks every action. */
function ActionSettings({ actions, onChange }: { actions: AssistantActions; onChange: (a: AssistantActions) => void }) {
  const { t } = useTranslation();
  const teams = useActionChoices('teams').data ?? [];
  const attrs = useActionChoices('conversation-attributes').data ?? [];
  const [labels, setLabels] = useState(actions.labels.allowed.join(', '));
  const problems = actionProblems(actions);
  const put = <K extends keyof AssistantActions>(k: K, v: AssistantActions[K]) => onChange({ ...actions, [k]: v });
  const teamOf = (id: string) => actions.teams.allowed.find((x) => x.teamId === id);
  return (
    <SectionCard title={t('ai.assistant.actions.title')}>
      <div className="flex flex-col gap-4">
        <p className="text-xs text-muted-foreground">{t('ai.assistant.actions.intro')}</p>
        <CheckboxField
          id="action-labels"
          label={t('ai.assistant.actions.labels')}
          checked={actions.labels.enabled}
          onCheckedChange={(v) => put('labels', { ...actions.labels, enabled: v })}
        />
        {actions.labels.enabled ? (
          <TextField
            id="action-labels-allowed"
            label={t('ai.assistant.actions.labelsAllowed')}
            hint={t('ai.assistant.actions.labelsHint')}
            value={labels}
            onChange={(e) => {
              setLabels(e.target.value);
              const list = e.target.value
                .split(',')
                .map((l) => l.trim().toLowerCase())
                .filter((l, i, all) => l !== '' && l.length <= ACTION_LIMITS.label && all.indexOf(l) === i)
                .slice(0, ACTION_LIMITS.labels);
              put('labels', { enabled: true, allowed: list });
            }}
            error={problems.includes('labels') ? t('ai.assistant.actions.labelsRequired') : undefined}
          />
        ) : null}
        <CheckboxField
          id="action-priority"
          label={t('ai.assistant.actions.priority')}
          checked={actions.priority.enabled}
          onCheckedChange={(v) => put('priority', { enabled: v })}
        />
        <CheckboxField
          id="action-contact"
          label={t('ai.assistant.actions.contactFields')}
          checked={actions.contactFields.enabled}
          onCheckedChange={(v) => put('contactFields', { enabled: v })}
        />
        <p className="-mt-3 text-xs text-muted-foreground">{t('ai.assistant.actions.contactFieldsHint')}</p>
        <CheckboxField
          id="action-attributes"
          label={t('ai.assistant.actions.attributes')}
          checked={actions.conversationAttributes.enabled}
          onCheckedChange={(v) => put('conversationAttributes', { ...actions.conversationAttributes, enabled: v })}
        />
        {actions.conversationAttributes.enabled ? (
          <fieldset className="ms-6 flex flex-col gap-2">
            <legend className="sr-only">{t('ai.assistant.actions.attributes')}</legend>
            {attrs.length === 0 ? (
              <p className="text-sm text-muted-foreground">{t('ai.assistant.actions.noAttributes')}</p>
            ) : (
              attrs.map((a) => (
                <CheckboxField
                  key={a.value}
                  id={`action-attr-${a.value}`}
                  label={a.label}
                  checked={actions.conversationAttributes.allowed.includes(a.value)}
                  onCheckedChange={(v) =>
                    put('conversationAttributes', {
                      enabled: true,
                      allowed: v
                        ? [...actions.conversationAttributes.allowed, a.value].slice(0, ACTION_LIMITS.attributes)
                        : actions.conversationAttributes.allowed.filter((k) => k !== a.value),
                    })
                  }
                />
              ))
            )}
            {problems.includes('attributes') ? (
              <p className="text-xs text-destructive">{t('ai.assistant.actions.pickOne')}</p>
            ) : null}
          </fieldset>
        ) : null}
        <CheckboxField
          id="action-teams"
          label={t('ai.assistant.actions.teams')}
          checked={actions.teams.enabled}
          onCheckedChange={(v) => put('teams', { ...actions.teams, enabled: v })}
        />
        {actions.teams.enabled ? (
          <fieldset className="ms-6 flex flex-col gap-3">
            <legend className="sr-only">{t('ai.assistant.actions.teams')}</legend>
            {teams.length === 0 ? (
              <p className="text-sm text-muted-foreground">{t('ai.assistant.actions.noTeams')}</p>
            ) : (
              teams.map((tm) => {
                const picked = teamOf(tm.value);
                return (
                  <div key={tm.value} className="flex flex-col gap-1">
                    <CheckboxField
                      id={`action-team-${tm.value}`}
                      label={tm.label}
                      checked={picked !== undefined}
                      onCheckedChange={(v) =>
                        put('teams', {
                          enabled: true,
                          allowed: v
                            ? [...actions.teams.allowed, { teamId: tm.value, when: '' }].slice(0, ACTION_LIMITS.teams)
                            : actions.teams.allowed.filter((x) => x.teamId !== tm.value),
                        })
                      }
                    />
                    {picked ? (
                      <TextField
                        id={`action-team-when-${tm.value}`}
                        label={t('ai.assistant.actions.when', { team: tm.label })}
                        maxLength={ACTION_LIMITS.when}
                        placeholder={t('ai.assistant.actions.whenPlaceholder')}
                        value={picked.when}
                        onChange={(e) =>
                          put('teams', {
                            enabled: true,
                            allowed: actions.teams.allowed.map((x) =>
                              x.teamId === tm.value ? { ...x, when: e.target.value } : x,
                            ),
                          })
                        }
                      />
                    ) : null}
                  </div>
                );
              })
            )}
            {problems.includes('teams') ? (
              <p className="text-xs text-destructive">{t('ai.assistant.actions.pickOne')}</p>
            ) : null}
          </fieldset>
        ) : null}
        <CheckboxField
          id="action-resolve"
          label={t('ai.assistant.actions.resolve')}
          checked={actions.resolve.enabled}
          onCheckedChange={(v) => put('resolve', { ...actions.resolve, enabled: v })}
        />
        {actions.resolve.enabled ? (
          <LongText
            id="action-resolve-message"
            label={t('ai.assistant.actions.resolveMessage')}
            hint={t('ai.assistant.actions.resolveHint')}
            value={actions.resolve.message}
            max={ACTION_LIMITS.resolveMessage}
            onChange={(v) => put('resolve', { enabled: true, message: v })}
            error={problems.includes('resolve') ? t('ai.assistant.actions.resolveRequired') : undefined}
          />
        ) : null}
        <CheckboxField
          id="action-note"
          label={t('ai.assistant.actions.handoffNote')}
          checked={actions.handoffNote.enabled}
          onCheckedChange={(v) => put('handoffNote', { enabled: v })}
        />
      </div>
    </SectionCard>
  );
}

function LongText(props: {
  id: string;
  label: string;
  hint: string;
  value: string;
  max: number;
  onChange: (v: string) => void;
  error?: string;
}) {
  return (
    <div className="flex flex-col gap-1">
      <Label htmlFor={props.id}>{props.label}</Label>
      <Textarea
        id={props.id}
        rows={4}
        maxLength={props.max}
        value={props.value}
        aria-invalid={props.error ? true : undefined}
        aria-describedby={`${props.id}-hint`}
        onChange={(e) => props.onChange(e.target.value)}
      />
      <p id={`${props.id}-hint`} className="text-xs text-muted-foreground">
        {props.hint}
      </p>
      {props.error ? <p className="text-xs text-destructive">{props.error}</p> : null}
    </div>
  );
}

interface Line {
  turn: AssistantTestTurn;
  result?: AssistantTestResult;
}

/** The test chat: the settings as typed answer questions; nothing is saved or sent (spec 0048 §9). */
function TestChat({ assistant, disabled }: { assistant: Assistant; disabled: boolean }) {
  const { t, i18n } = useTranslation();
  const test = useTestAssistant();
  const [lines, setLines] = useState<Line[]>([]);
  const [draft, setDraft] = useState('');
  const [memoryText, setMemoryText] = useState('');
  const handedOver = lines.some((l) => l.result?.action === 'handoff');

  const ask = (e: FormEvent) => {
    e.preventDefault();
    const text = draft.trim();
    if (text === '' || test.isPending) return;
    const turns = withTurn(
      lines.map((l) => l.turn),
      { role: 'customer', text },
    );
    setLines((ls) => [...ls, { turn: { role: 'customer', text } }]);
    setDraft('');
    const memories = memoryText
      .split('\n')
      .map((m) => m.trim())
      .filter((m) => m !== '')
      .slice(0, ASSISTANT_LIMITS.testMemories);
    test.mutate(
      { assistant, turns, memories },
      {
        onSuccess: (r) =>
          setLines((ls) => [
            ...ls,
            {
              turn: { role: 'assistant', text: r.action === 'reply' ? r.text : assistant.handoffMessage },
              result: r,
            },
          ]),
      },
    );
  };

  return (
    <SectionCard title={t('ai.assistant.test.title')}>
      <div className="flex flex-col gap-3">
        <p className="text-xs text-muted-foreground">{t('ai.assistant.test.hint')}</p>
        <LongText
          id="assistant-test-memories"
          label={t('ai.assistant.testMemories')}
          hint={t('ai.assistant.testMemoriesHint')}
          value={memoryText}
          max={ASSISTANT_LIMITS.testMemories * 301}
          onChange={setMemoryText}
        />
        <ol className="flex max-h-96 flex-col gap-2 overflow-y-auto" aria-label={t('ai.assistant.test.title')}>
          {lines.map((l, i) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: the chat only grows until it is cleared
            <li key={i} className={l.turn.role === 'customer' ? 'self-end' : 'self-start'}>
              <div
                className={
                  l.turn.role === 'customer'
                    ? 'rounded-lg bg-primary px-3 py-2 text-sm text-primary-foreground'
                    : 'rounded-lg bg-muted px-3 py-2 text-sm'
                }
              >
                {l.turn.text}
              </div>
              {l.result ? <Outcome result={l.result} lang={i18n.language} /> : null}
            </li>
          ))}
          {test.isPending ? (
            <li className="self-start text-xs text-muted-foreground" aria-live="polite">
              {t('ai.assistant.test.working')}
            </li>
          ) : null}
        </ol>
        {test.error ? <FormError message={errorText(t, test.error)} /> : null}
        <form className="flex flex-col gap-2" onSubmit={ask}>
          <Label htmlFor="assistant-test-input" className="sr-only">
            {t('ai.assistant.test.label')}
          </Label>
          <Textarea
            id="assistant-test-input"
            rows={2}
            maxLength={ASSISTANT_LIMITS.rules}
            placeholder={t('ai.assistant.test.placeholder')}
            value={draft}
            disabled={handedOver}
            onChange={(e) => setDraft(e.target.value)}
          />
          <div className="flex justify-end gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={lines.length === 0 || test.isPending}
              onClick={() => {
                test.reset();
                setLines([]);
              }}
            >
              {t('ai.assistant.test.clear')}
            </Button>
            <Button type="submit" size="sm" disabled={disabled || handedOver || test.isPending || draft.trim() === ''}>
              {t('ai.assistant.test.send')}
            </Button>
          </div>
        </form>
      </div>
    </SectionCard>
  );
}

function Outcome({ result, lang }: { result: AssistantTestResult; lang: string }) {
  const { t } = useTranslation();
  return (
    <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
      {result.action === 'handoff' ? (
        <Badge variant="outline">{t(`ai.assistant.test.reasons.${result.reason}`)}</Badge>
      ) : null}
      {result.actions.map((a, i) => (
        <Badge
          // biome-ignore lint/suspicious/noArrayIndexKey: the list of one answer never changes
          key={i}
          variant={a.outcome === 'refused' || a.outcome === 'failed' ? 'outline' : 'secondary'}
          title={a.result || undefined}
        >
          {t(`ai.assistant.test.actions.${a.kind}`)}
          {a.name ? `: ${a.name}` : ''}
          {` · ${t(`ai.assistant.test.${a.outcome}`)}`}
        </Badge>
      ))}
      {result.sources.length > 0 ? (
        <span>
          {t('ai.copilot.sources')}: {result.sources.map((s) => s.title).join(', ')}
        </span>
      ) : null}
      <span className="tabular-nums">{usd(result.costUsd, lang)}</span>
    </div>
  );
}
