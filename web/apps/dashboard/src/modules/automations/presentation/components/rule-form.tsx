import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { FormError } from '@omni/ui/components/form-alert';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { PlayIcon, PlusIcon } from 'lucide-react';
import { type FormEvent, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { cleanOptions, optionsReady } from '@/modules/conversations';

import {
  type Action,
  type AutomationEvent,
  assistConflict,
  blankAction,
  type Condition,
  EVENTS,
  eventWaits,
  fieldsFor,
  flowConflict,
  LIMITS,
  type RuleFields,
  splitWait,
  type TestResult,
  validWait,
  WAIT_UNITS,
  type WaitUnit,
  waitMinutes,
} from '../../domain/automation';
import { ActionRow } from './action-editor';
import { type Choices, GroupEditor, type GroupState, type Keyed } from './condition-editor';

const EMPTY: RuleFields = {
  name: '',
  description: '',
  event: 'message_received',
  waitMinutes: null,
  conditions: { match: 'all', conditions: [], groups: [] },
  actions: [blankAction('add_tags')],
  stopAfterMatch: false,
};

/** Resolve always goes last (§5.3). */
const ordered = (actions: Action[]) => [
  ...actions.filter((a) => a.type !== 'resolve'),
  ...actions.filter((a) => a.type === 'resolve'),
];

/** Name, event, the conditions in groups and the ordered actions of a rule, with its test (spec 0031 §9). */
export function RuleForm({
  initial,
  choices,
  busy,
  error,
  nameError,
  testing,
  testResult,
  testError,
  onTest,
  onSubmit,
  onCancel,
}: {
  initial?: RuleFields;
  choices: Choices;
  busy: boolean;
  error?: string;
  nameError?: string;
  testing: boolean;
  testResult?: TestResult;
  testError?: string;
  onTest: (fields: RuleFields) => void;
  onSubmit: (fields: RuleFields) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const start = initial ?? EMPTY;
  const counter = useRef(0);
  const nextKey = () => counter.current++;
  const keyed = <T,>(value: T): Keyed<T> => ({ key: nextKey(), value });
  const [name, setName] = useState(start.name);
  const [description, setDescription] = useState(start.description);
  const [event, setEvent] = useState<AutomationEvent>(start.event);
  const [stop, setStop] = useState(start.stopAfterMatch);
  // Spec 0052: the wait of the two waiting events, one hour unless the rule has its own.
  const startWait = splitWait(start.waitMinutes ?? 60);
  const [waitValue, setWaitValue] = useState(String(startWait.value));
  const [waitUnit, setWaitUnit] = useState<WaitUnit>(startWait.unit);
  const waits = eventWaits(event);
  const wait = waitMinutes(Number(waitValue), waitUnit);
  const waitBad = waits && !validWait(wait);
  const [root, setRoot] = useState<GroupState>(() => ({
    key: nextKey(),
    match: start.conditions.match,
    items: start.conditions.conditions.map(keyed),
  }));
  const [groups, setGroups] = useState<GroupState[]>(() =>
    start.conditions.groups.map((g) => ({ key: nextKey(), match: g.match, items: g.conditions.map(keyed) })),
  );
  const [actions, setActions] = useState(() => start.actions.map(keyed));

  const fields = fieldsFor(event);
  const total = root.items.length + groups.reduce((n, g) => n + g.items.length, 0);
  const canAdd = total < LIMITS.conditions;

  const changeEvent = (next: AutomationEvent) => {
    // The message fields only exist for message_received: drop them when the event changes.
    const allowed = new Set(fieldsFor(next));
    const keep = (g: GroupState) => ({ ...g, items: g.items.filter((i) => allowed.has(i.value.field)) });
    setRoot(keep);
    setGroups((gs) => gs.map(keep));
    setEvent(next);
  };

  // A message with options goes only with valid options and a text of at most 1024 characters (spec 0062).
  const optionsOk = actions.every(
    (a) =>
      a.value.type !== 'send_message' ||
      !a.value.options ||
      optionsReady(a.value.body ?? '', a.value.options.items, a.value.options.listButton ?? ''),
  );

  const collect = (): RuleFields => {
    const conds = (g: GroupState): Condition[] => g.items.map((i) => i.value);
    return {
      name: name.trim(),
      description: description.trim(),
      event,
      waitMinutes: waits ? wait : null,
      conditions: {
        match: root.match,
        conditions: conds(root),
        groups: groups.filter((g) => g.items.length > 0).map((g) => ({ match: g.match, conditions: conds(g) })),
      },
      actions: ordered(actions.map((a) => a.value)).map((a) => {
        const out = a.body !== undefined ? { ...a, body: a.body.trim() } : a;
        // Spec 0062: the options go trimmed, and only with a message to the customer.
        if (out.type !== 'send_message' || !out.options) return out;
        return { ...out, options: cleanOptions(out.options.items, out.options.listButton ?? '') };
      }),
      stopAfterMatch: stop,
    };
  };

  const move = (i: number, delta: -1 | 1) =>
    setActions((r) => {
      const next = [...r];
      const [row] = next.splice(i, 1);
      if (row) next.splice(i + delta, 0, row);
      return next;
    });

  const conflict = assistConflict(actions.map((a) => a.value));
  const flowClash = flowConflict(actions.map((a) => a.value));
  const flowMissing = actions.some((a) => a.value.type === 'start_flow' && !a.value.flowId);
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (conflict || flowClash || flowMissing || waitBad) return;
    onSubmit(collect());
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
      <TextField
        id="rule-name"
        label={t('automations.form.name')}
        value={name}
        maxLength={LIMITS.name}
        required
        error={nameError}
        onChange={(e) => setName(e.target.value)}
      />
      <TextField
        id="rule-description"
        label={t('automations.form.description')}
        value={description}
        maxLength={LIMITS.description}
        onChange={(e) => setDescription(e.target.value)}
      />
      <SelectField
        id="rule-event"
        label={t('automations.form.event')}
        value={event}
        onValueChange={(v) => changeEvent(v as AutomationEvent)}
        options={EVENTS.map((ev) => ({ value: ev, label: t(`automations.events.${ev}`) }))}
      />
      {waits ? (
        <div className="flex flex-col gap-1">
          <div className="flex items-end gap-2">
            <TextField
              id="rule-wait"
              label={t('automations.form.wait')}
              type="number"
              inputMode="numeric"
              min={1}
              value={waitValue}
              error={waitBad ? t('automations.form.waitInvalid') : undefined}
              onChange={(e) => setWaitValue(e.target.value)}
            />
            <SelectField
              id="rule-wait-unit"
              label={t('automations.form.waitUnit')}
              value={waitUnit}
              onValueChange={(v) => setWaitUnit(v as WaitUnit)}
              options={WAIT_UNITS.map((u) => ({ value: u, label: t(`automations.form.units.${u}`) }))}
            />
          </div>
          <p className="text-xs text-muted-foreground">{t(`automations.form.waitHint.${event}`)}</p>
        </div>
      ) : null}
      <section aria-labelledby="rule-conditions" className="flex flex-col gap-3">
        <h3 id="rule-conditions" className="text-sm font-semibold">
          {t('automations.form.conditions')}
        </h3>
        {total === 0 ? <p className="text-xs text-muted-foreground">{t('automations.form.noConditions')}</p> : null}
        <GroupEditor
          id="rule-root"
          group={root}
          fields={fields}
          choices={choices}
          canAdd={canAdd}
          nextKey={nextKey}
          onChange={setRoot}
        />
        {groups.map((g, i) => (
          <div key={g.key} className="rounded-md border border-dashed p-3">
            <GroupEditor
              id={`rule-group-${g.key}`}
              title={t('automations.form.group', { n: i + 1 })}
              group={g}
              fields={fields}
              choices={choices}
              canAdd={canAdd}
              nextKey={nextKey}
              onChange={(next) => setGroups((all) => all.map((x) => (x.key === g.key ? next : x)))}
              onRemove={() => setGroups((all) => all.filter((x) => x.key !== g.key))}
            />
          </div>
        ))}
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="self-start"
          disabled={!canAdd}
          onClick={() => setGroups((all) => [...all, { key: nextKey(), match: 'any', items: [] }])}
        >
          <PlusIcon aria-hidden="true" />
          {t('automations.form.addGroup')}
        </Button>
      </section>
      <section aria-labelledby="rule-actions" className="flex flex-col gap-3">
        <h3 id="rule-actions" className="text-sm font-semibold">
          {t('automations.form.actions')}
        </h3>
        <ol className="flex flex-col gap-3">
          {actions.map((r, i) => (
            <ActionRow
              key={r.key}
              id={`rule-action-${r.key}`}
              index={i}
              count={actions.length}
              action={r.value}
              choices={choices}
              onChange={(a) => setActions((all) => all.map((x) => (x.key === r.key ? { ...x, value: a } : x)))}
              onMove={(d) => move(i, d)}
              onRemove={() => setActions((all) => all.filter((x) => x.key !== r.key))}
            />
          ))}
        </ol>
        <p className="text-xs text-muted-foreground">{t('automations.form.limits')}</p>
        <Button
          type="button"
          variant="outline"
          className="self-start"
          disabled={actions.length >= LIMITS.actions}
          onClick={() => setActions((all) => [...all, keyed(blankAction('add_tags'))])}
        >
          <PlusIcon aria-hidden="true" />
          {t('automations.form.addAction')}
        </Button>
      </section>
      <CheckboxField id="rule-stop" label={t('automations.form.stop')} checked={stop} onCheckedChange={setStop} />
      <section aria-live="polite" className="flex flex-col gap-2 rounded-md bg-muted/50 p-3 text-sm">
        <Button
          type="button"
          variant="secondary"
          size="sm"
          className="self-start"
          disabled={testing || actions.length === 0}
          onClick={() => onTest(collect())}
        >
          <PlayIcon aria-hidden="true" />
          {testing ? t('automations.test.running') : t('automations.test.run')}
        </Button>
        {testError ? <p role="alert">{testError}</p> : null}
        {testResult ? (
          <>
            <p>
              {testResult.matched === 0
                ? t('automations.test.none', { sample: testResult.sample })
                : t('automations.test.result', { sample: testResult.sample, matched: testResult.matched })}
            </p>
            {testResult.items.length > 0 ? (
              <ul className="list-inside list-disc text-muted-foreground">
                {testResult.items.map((m) => (
                  <li key={m.conversationId}>
                    {t('automations.test.item', { number: m.number })}
                    {m.contactName ? ` · ${m.contactName}` : ''}
                  </li>
                ))}
              </ul>
            ) : null}
          </>
        ) : null}
      </section>
      {conflict ? <FormError message={t('automations.form.aiAssistConflict')} /> : null}
      {flowClash ? <FormError message={t('automations.form.flowConflict')} /> : null}
      {error ? <FormError message={error} /> : null}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onCancel}>
          {t('automations.cancel')}
        </Button>
        <Button type="submit" disabled={busy || actions.length === 0 || conflict || !optionsOk}>
          {busy ? t('automations.saving') : t('automations.save')}
        </Button>
      </div>
    </form>
  );
}
