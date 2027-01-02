import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Input } from '@omni/ui/components/input';
import { SelectField } from '@omni/ui/components/select-field';
import { PlusIcon, Trash2Icon, XIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import {
  blankCondition,
  CHANNELS,
  type Condition,
  type ConditionField,
  CSAT_RATINGS,
  fieldsFor,
  type Match,
  type Operator,
  opsOf,
  PRIORITIES,
  parseList,
  SLA_TARGETS,
  STATUSES,
  TONES,
  type ValueKind,
  valueKind,
} from '../../domain/automation';

export interface Option {
  value: string;
  label: string;
}

/** Inboxes, people and teams of the company, for conditions and actions that name them. */
export interface Choices {
  inboxes: readonly Option[];
  people: readonly Option[];
  teams: readonly Option[];
  /** Active SLA policies (spec 0034), for the apply_sla action. */
  policies: readonly Option[];
  /** Published flows (spec 0063), for the start_flow action. */
  flows?: readonly Option[];
  /** The stages of the pipelines as «Pipeline · Stage» (spec 0077), for deal_stage. */
  stages?: readonly Option[];
}

export interface Keyed<T> {
  key: number;
  value: T;
}

export interface GroupState {
  key: number;
  match: Match;
  items: Keyed<Condition>[];
}

function useOptions(kind: ValueKind, choices: Choices): readonly Option[] | null {
  const { t } = useTranslation();
  switch (kind) {
    case 'inboxes':
      return choices.inboxes;
    case 'people':
      return choices.people;
    case 'teams':
      return choices.teams;
    case 'channels':
      return CHANNELS.map((c) => ({ value: c, label: t(`automations.channels.${c}`) }));
    case 'statuses':
      return STATUSES.map((s) => ({ value: s, label: t(`automations.statuses.${s}`) }));
    case 'priorities':
      return PRIORITIES.map((p) => ({ value: p, label: t(`automations.priorities.${p}`) }));
    case 'slaTargets':
      return SLA_TARGETS.map((k) => ({ value: k, label: t(`automations.slaTargets.${k}`) }));
    case 'ratings':
      return CSAT_RATINGS.map((r) => ({ value: r, label: t(`automations.ratings.r${r}`) }));
    case 'tones':
      return TONES.map((v) => ({ value: v, label: t(`automations.tones.${v}`) }));
    case 'stages':
      return choices.stages ?? [];
    default:
      return null;
  }
}

function Values({
  id,
  kind,
  values,
  choices,
  onChange,
}: {
  id: string;
  kind: ValueKind;
  values: string[];
  choices: Choices;
  onChange: (values: string[]) => void;
}) {
  const { t } = useTranslation();
  const [text, setText] = useState(values.join(', '));
  const options = useOptions(kind, choices);
  if (kind === 'none') return null;
  if (kind === 'bool' || kind === 'hours') {
    const opts =
      kind === 'bool'
        ? [
            { value: 'true', label: t('automations.form.yes') },
            { value: 'false', label: t('automations.form.no') },
          ]
        : [
            { value: 'inside', label: t('automations.form.inside') },
            { value: 'outside', label: t('automations.form.outside') },
          ];
    return (
      <SelectField
        id={id}
        label={t('automations.form.value')}
        value={values[0] ?? ''}
        onValueChange={(v) => onChange([v])}
        options={opts}
      />
    );
  }
  if (options) {
    return (
      <fieldset className="flex flex-col gap-1">
        <legend className="mb-1 text-sm font-medium">{t('automations.form.values')}</legend>
        <div className="flex max-h-40 flex-wrap gap-x-4 gap-y-1 overflow-y-auto">
          {options.map((o) => (
            <CheckboxField
              key={o.value}
              id={`${id}-${o.value}`}
              label={o.label}
              checked={values.includes(o.value)}
              onCheckedChange={(c) => onChange(c ? [...values, o.value] : values.filter((v) => v !== o.value))}
            />
          ))}
        </div>
      </fieldset>
    );
  }
  const many = kind === 'words' || kind === 'tags';
  return (
    <div className="flex flex-col gap-1">
      <label htmlFor={id} className="text-sm font-medium">
        {many ? t('automations.form.values') : t('automations.form.value')}
      </label>
      <Input
        id={id}
        value={text}
        maxLength={many ? 2100 : 100}
        aria-describedby={many ? `${id}-hint` : undefined}
        onChange={(e) => {
          setText(e.target.value);
          onChange(many ? parseList(e.target.value) : [e.target.value.trim()].filter(Boolean));
        }}
      />
      {many ? (
        <span id={`${id}-hint`} className="text-xs text-muted-foreground">
          {t('automations.form.listHint')}
        </span>
      ) : null}
    </div>
  );
}

function ConditionRow({
  id,
  condition,
  fields,
  choices,
  onChange,
  onRemove,
}: {
  id: string;
  condition: Condition;
  fields: readonly ConditionField[];
  choices: Choices;
  onChange: (c: Condition) => void;
  onRemove: () => void;
}) {
  const { t } = useTranslation();
  const kind = valueKind(condition.field, condition.op);
  return (
    <li className="flex flex-col gap-2 rounded-md border p-3">
      <div className="grid items-end gap-2 sm:grid-cols-[1fr_1fr_auto]">
        <SelectField
          id={`${id}-field`}
          label={t('automations.form.field')}
          value={condition.field}
          onValueChange={(v) => onChange(blankCondition(v as ConditionField))}
          options={fields.map((f) => ({ value: f, label: t(`automations.fields.${f}`) }))}
        />
        <SelectField
          id={`${id}-op`}
          label={t('automations.form.op')}
          value={condition.op}
          onValueChange={(v) => {
            const op = v as Operator;
            const next = valueKind(condition.field, op);
            onChange({ ...condition, op, values: next === kind ? condition.values : blankValues(next) });
          }}
          options={opsOf(condition.field).map((o) => ({ value: o, label: t(`automations.ops.${o}`) }))}
        />
        <Button
          type="button"
          size="icon"
          variant="ghost"
          aria-label={t('automations.form.removeCondition')}
          onClick={onRemove}
        >
          <XIcon aria-hidden="true" />
        </Button>
      </div>
      <Values
        key={`${condition.field}-${condition.op}`}
        id={`${id}-values`}
        kind={kind}
        values={condition.values}
        choices={choices}
        onChange={(values) => onChange({ ...condition, values })}
      />
    </li>
  );
}

const blankValues = (kind: ValueKind) => (kind === 'bool' ? ['true'] : kind === 'hours' ? ['outside'] : []);

/** One group of conditions: how they join and the list, with a way to add one. */
export function GroupEditor({
  id,
  title,
  group,
  fields,
  choices,
  canAdd,
  nextKey,
  onChange,
  onRemove,
}: {
  id: string;
  title?: string;
  group: GroupState;
  fields: readonly ConditionField[];
  choices: Choices;
  canAdd: boolean;
  nextKey: () => number;
  onChange: (g: GroupState) => void;
  onRemove?: () => void;
}) {
  const { t } = useTranslation();
  const first = fields[0] as ConditionField;
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-end gap-2">
        {title ? <span className="pb-2 text-sm font-medium">{title}</span> : null}
        <div className="w-56">
          <SelectField
            id={`${id}-match`}
            label={t('automations.form.matchLabel')}
            value={group.match}
            onValueChange={(v) => onChange({ ...group, match: v as Match })}
            options={(['all', 'any'] as const).map((m) => ({ value: m, label: t(`automations.form.match.${m}`) }))}
          />
        </div>
        {onRemove ? (
          <Button
            type="button"
            size="icon"
            variant="ghost"
            aria-label={t('automations.form.removeGroup')}
            onClick={onRemove}
          >
            <Trash2Icon aria-hidden="true" />
          </Button>
        ) : null}
      </div>
      <ul className="flex flex-col gap-2">
        {group.items.map((item) => (
          <ConditionRow
            key={item.key}
            id={`${id}-c${item.key}`}
            condition={item.value}
            fields={fields}
            choices={choices}
            onChange={(c) =>
              onChange({ ...group, items: group.items.map((x) => (x.key === item.key ? { ...x, value: c } : x)) })
            }
            onRemove={() => onChange({ ...group, items: group.items.filter((x) => x.key !== item.key) })}
          />
        ))}
      </ul>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="self-start"
        disabled={!canAdd}
        onClick={() =>
          onChange({ ...group, items: [...group.items, { key: nextKey(), value: blankCondition(first) }] })
        }
      >
        <PlusIcon aria-hidden="true" />
        {t('automations.form.addCondition')}
      </Button>
    </div>
  );
}

/** The fields a Condition block of a flow tests (spec 0063): those of rules that do not read a message. */
const FLOW_FIELDS = fieldsFor('conversation_created');

/** One group of conditions for the Condition block of a flow (spec 0063). */
export function FlowConditionsEditor({
  id,
  group,
  choices,
  nextKey,
  onChange,
}: {
  id: string;
  group: GroupState;
  choices: Choices;
  nextKey: () => number;
  onChange: (g: GroupState) => void;
}) {
  return (
    <GroupEditor
      id={id}
      group={group}
      fields={FLOW_FIELDS}
      choices={choices}
      canAdd={group.items.length < 20}
      nextKey={nextKey}
      onChange={onChange}
    />
  );
}
