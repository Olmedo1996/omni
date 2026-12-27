import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Input } from '@omni/ui/components/input';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { ArrowDownIcon, ArrowUpIcon, CopyIcon, PlusIcon, Trash2Icon, XIcon } from 'lucide-react';
import { type ReactNode, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { type Choices, type Condition, FlowConditionsEditor, type GroupState, type Match } from '@/modules/automations';

import {
  FLOW_ACTIONS,
  type FlowAction,
  type FlowActionType,
  type FlowNode,
  type FlowOption,
  freshId,
  LIMITS,
  type NodeData,
  PRIORITIES,
  type Priority,
  SAVE_TO,
  type SaveTo,
  type Unit,
  VALIDATIONS,
  type Validation,
} from '../../domain/flow';
import { BlockIcon } from './block-icon';
import { DurationField, TextAreaField } from './fields';

const NONE = '__none';
const KEEP = '__keep';

function toGroup(raw: Record<string, unknown> | undefined, nextKey: () => number): GroupState {
  const match: Match = raw?.match === 'any' ? 'any' : 'all';
  const list = Array.isArray(raw?.conditions) ? (raw.conditions as Condition[]) : [];
  return { key: nextKey(), match, items: list.map((value) => ({ key: nextKey(), value })) };
}

function fromGroup(g: GroupState): Record<string, unknown> {
  return { match: g.match, conditions: g.items.map((i) => i.value) };
}

const saveToKey = (s: SaveTo) =>
  s === ''
    ? 'none'
    : s === 'contact.name'
      ? 'name'
      : s === 'contact.email'
        ? 'email'
        : s === 'contact.phone'
          ? 'phone'
          : 'attribute';

function blankAction(type: FlowActionType): FlowAction {
  switch (type) {
    case 'add_tags':
    case 'remove_tags':
      return { type, tags: [] };
    case 'set_priority':
      return { type, priority: 'medium' };
    case 'set_team':
      return { type, teamId: null };
    case 'assign':
      return { type, userId: null };
  }
}

function TagsInput({
  id,
  value,
  label,
  hint,
  onChange,
}: {
  id: string;
  value: string[];
  label: string;
  hint: string;
  onChange: (tags: string[]) => void;
}) {
  // The text is kept as typed, so a comma being written does not vanish.
  const [text, setText] = useState(value.join(', '));
  return (
    <TextField
      id={id}
      label={label}
      hint={hint}
      value={text}
      onChange={(e) => {
        setText(e.target.value);
        onChange(
          e.target.value
            .split(',')
            .map((s) => s.trim())
            .filter(Boolean)
            .slice(0, LIMITS.tags),
        );
      }}
    />
  );
}

/** The settings of the chosen block, on the right of the canvas (spec 0063 §9). */
export function NodePanel({
  node,
  name,
  problems,
  choices,
  ruleLink,
  onChange,
  onDuplicate,
  onRemove,
  onClose,
  disabled,
}: {
  node: FlowNode;
  name: string;
  problems: string[];
  choices: Choices;
  /** A link to the rules, for the Start block. */
  ruleLink: ReactNode;
  onChange: (data: NodeData) => void;
  onDuplicate: () => void;
  onRemove: () => void;
  onClose: () => void;
  disabled: boolean;
}) {
  const { t } = useTranslation();
  const d = node.data;
  const id = `node-${node.id}`;
  const set = (patch: Partial<NodeData>) => onChange({ ...d, ...patch });
  const counter = useRef(0);
  const nextKey = () => counter.current++;
  const [group, setGroup] = useState<GroupState>(() => toGroup(d.conditions, nextKey));
  const units: Record<Unit, string> = {
    minutes: t('flows.units.minutes'),
    hours: t('flows.units.hours'),
    days: t('flows.units.days'),
  };
  const vars = { contactVar: '{{contact.name}}', answerVar: '{{answers.correo}}' };

  const text = (label: string, hint?: string) => (
    <TextAreaField
      id={`${id}-text`}
      label={label}
      hint={hint}
      value={d.text ?? ''}
      maxLength={LIMITS.text}
      onChange={(v) => set({ text: v })}
    />
  );

  const timeout = () => (
    <DurationField
      id={`${id}-timeout`}
      label={t('flows.panel.timeout')}
      hint={`${t('flows.panel.timeoutHint')} ${t('flows.panel.timeoutDefault')}`}
      minutes={d.timeoutMinutes ?? 0}
      units={units}
      unitLabel={t('flows.panel.unit')}
      onChange={(m) => set({ timeoutMinutes: m })}
    />
  );

  const options = d.options ?? [];
  const setOptions = (next: FlowOption[]) => set({ options: next });
  const moveOption = (i: number, by: number) => {
    const next = [...options];
    const [o] = next.splice(i, 1);
    if (!o) return;
    next.splice(i + by, 0, o);
    setOptions(next);
  };

  const actions = d.actions ?? [];
  // Stable keys for the actions, so removing one keeps the fields of the others.
  const actionKeys = useRef<number[]>([]);
  while (actionKeys.current.length < actions.length) actionKeys.current.push(nextKey());
  actionKeys.current.length = actions.length;
  const setAction = (i: number, a: FlowAction) => set({ actions: actions.map((x, j) => (j === i ? a : x)) });
  const removeAction = (i: number) => {
    actionKeys.current.splice(i, 1);
    set({ actions: actions.filter((_, j) => j !== i) });
  };

  const teamOptions = [{ value: NONE, label: t('flows.panel.noTeam') }, ...choices.teams];
  const people = [{ value: NONE, label: t('flows.panel.nobody') }, ...choices.people];

  let body: ReactNode;
  switch (node.type) {
    case 'start':
      body = (
        <div className="flex flex-col gap-2 text-sm">
          <p className="text-muted-foreground">{t('flows.panel.startHint')}</p>
          {ruleLink}
        </div>
      );
      break;
    case 'message':
      body = text(t('flows.panel.text'), t('flows.panel.textHint', vars));
      break;
    case 'question':
      body = (
        <>
          {text(t('flows.panel.question'), t('flows.panel.textHint', vars))}
          <fieldset className="flex flex-col gap-2">
            <legend className="text-sm font-medium">{t('flows.panel.options')}</legend>
            <p className="text-xs text-muted-foreground">{t('flows.panel.optionsHint')}</p>
            <ol className="flex flex-col gap-2">
              {options.map((o, i) => {
                const n = i + 1;
                return (
                  <li key={o.id} className="flex flex-col gap-1 rounded-md border p-2">
                    <div className="flex items-center gap-1">
                      <Input
                        aria-label={t('flows.panel.optionTitle', { n })}
                        placeholder={t('flows.panel.optionTitle', { n })}
                        value={o.title}
                        maxLength={LIMITS.optionTitle}
                        onChange={(e) =>
                          setOptions(options.map((x) => (x.id === o.id ? { ...x, title: e.target.value } : x)))
                        }
                      />
                      <Button
                        type="button"
                        size="icon"
                        variant="ghost"
                        disabled={i === 0}
                        aria-label={t('flows.panel.moveUp', { n })}
                        onClick={() => moveOption(i, -1)}
                      >
                        <ArrowUpIcon aria-hidden="true" />
                      </Button>
                      <Button
                        type="button"
                        size="icon"
                        variant="ghost"
                        disabled={i === options.length - 1}
                        aria-label={t('flows.panel.moveDown', { n })}
                        onClick={() => moveOption(i, 1)}
                      >
                        <ArrowDownIcon aria-hidden="true" />
                      </Button>
                      <Button
                        type="button"
                        size="icon"
                        variant="ghost"
                        disabled={options.length <= 1}
                        aria-label={t('flows.panel.removeOption', { n })}
                        onClick={() => setOptions(options.filter((x) => x.id !== o.id))}
                      >
                        <XIcon aria-hidden="true" />
                      </Button>
                    </div>
                    {options.length > 3 ? (
                      <Input
                        aria-label={t('flows.panel.optionDescription', { n })}
                        placeholder={t('flows.panel.optionDescription', { n })}
                        value={o.description ?? ''}
                        maxLength={LIMITS.optionDescription}
                        onChange={(e) =>
                          setOptions(options.map((x) => (x.id === o.id ? { ...x, description: e.target.value } : x)))
                        }
                      />
                    ) : null}
                  </li>
                );
              })}
            </ol>
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="self-start"
              disabled={options.length >= LIMITS.options}
              onClick={() =>
                setOptions([...options, { id: freshId('opt', options.map((o) => o.id).concat(node.id)), title: '' }])
              }
            >
              <PlusIcon aria-hidden="true" />
              {t('flows.panel.addOption')}
            </Button>
          </fieldset>
          {options.length > 3 ? (
            <TextField
              id={`${id}-list`}
              label={t('flows.panel.listButton')}
              hint={t('flows.panel.listButtonHint')}
              value={d.listButton ?? ''}
              maxLength={LIMITS.listButton}
              onChange={(e) => set({ listButton: e.target.value })}
            />
          ) : null}
          <TextField
            id={`${id}-key`}
            label={t('flows.panel.keyOptional')}
            hint={t('flows.panel.keyHint', vars)}
            value={d.key ?? ''}
            maxLength={LIMITS.key}
            onChange={(e) => set({ key: e.target.value.toLowerCase() })}
          />
          {timeout()}
        </>
      );
      break;
    case 'ask':
      body = (
        <>
          {text(t('flows.panel.question'), t('flows.panel.textHint', vars))}
          <TextField
            id={`${id}-key`}
            label={t('flows.panel.key')}
            hint={t('flows.panel.keyHint', vars)}
            value={d.key ?? ''}
            maxLength={LIMITS.key}
            onChange={(e) => set({ key: e.target.value.toLowerCase() })}
          />
          <SelectField
            id={`${id}-validate`}
            label={t('flows.panel.validate')}
            value={d.validate ?? 'text'}
            onValueChange={(v) => set({ validate: v as Validation })}
            options={VALIDATIONS.map((v) => ({ value: v, label: t(`flows.panel.validates.${v}`) }))}
          />
          <SelectField
            id={`${id}-save`}
            label={t('flows.panel.saveTo')}
            value={saveToKey(d.saveTo ?? '')}
            onValueChange={(v) => set({ saveTo: SAVE_TO.find((s) => saveToKey(s) === v) ?? '' })}
            options={SAVE_TO.map((s) => ({ value: saveToKey(s), label: t(`flows.panel.saveTargets.${saveToKey(s)}`) }))}
          />
          {d.saveTo === 'attribute' ? (
            <TextField
              id={`${id}-attribute`}
              label={t('flows.panel.attribute')}
              hint={t('flows.panel.attributeHint')}
              value={d.attribute ?? ''}
              maxLength={LIMITS.key}
              onChange={(e) => set({ attribute: e.target.value })}
            />
          ) : null}
          <TextAreaField
            id={`${id}-retry`}
            label={t('flows.panel.retry')}
            hint={t('flows.panel.retryHint')}
            value={d.retry ?? ''}
            maxLength={LIMITS.text}
            onChange={(v) => set({ retry: v })}
          />
          {timeout()}
        </>
      );
      break;
    case 'condition':
      body = (
        <div className="flex flex-col gap-2">
          <p className="text-xs text-muted-foreground">{t('flows.panel.conditionsHint')}</p>
          <FlowConditionsEditor
            id={`${id}-conditions`}
            group={group}
            choices={choices}
            nextKey={nextKey}
            onChange={(g) => {
              setGroup(g);
              set({ conditions: fromGroup(g) });
            }}
          />
        </div>
      );
      break;
    case 'action':
      body = (
        <fieldset className="flex flex-col gap-2">
          <legend className="text-sm font-medium">{t('flows.panel.actions')}</legend>
          <ol className="flex flex-col gap-2">
            {actions.map((a, i) => {
              const n = i + 1;
              return (
                <li key={actionKeys.current[i]} className="flex flex-col gap-2 rounded-md border p-2">
                  <div className="flex items-end gap-1">
                    <div className="min-w-0 flex-1">
                      <SelectField
                        id={`${id}-a${i}-type`}
                        label={t('flows.panel.actionType', { n })}
                        value={a.type}
                        onValueChange={(v) => setAction(i, blankAction(v as FlowActionType))}
                        options={FLOW_ACTIONS.map((x) => ({ value: x, label: t(`flows.panel.actionTypes.${x}`) }))}
                      />
                    </div>
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      disabled={actions.length <= 1}
                      aria-label={t('flows.panel.removeAction', { n })}
                      onClick={() => removeAction(i)}
                    >
                      <Trash2Icon aria-hidden="true" />
                    </Button>
                  </div>
                  {a.type === 'add_tags' || a.type === 'remove_tags' ? (
                    <TagsInput
                      id={`${id}-a${i}-tags`}
                      label={t('flows.panel.tags')}
                      hint={t('flows.panel.tagsHint')}
                      value={a.tags ?? []}
                      onChange={(tags) => setAction(i, { ...a, tags })}
                    />
                  ) : null}
                  {a.type === 'set_priority' ? (
                    <SelectField
                      id={`${id}-a${i}-priority`}
                      label={t('flows.panel.priority')}
                      value={a.priority ?? 'none'}
                      onValueChange={(v) => setAction(i, { ...a, priority: v as Priority })}
                      options={PRIORITIES.map((p) => ({ value: p, label: t(`flows.panel.priorities.${p}`) }))}
                    />
                  ) : null}
                  {a.type === 'set_team' ? (
                    <SelectField
                      id={`${id}-a${i}-team`}
                      label={t('flows.panel.team')}
                      value={a.teamId ?? NONE}
                      onValueChange={(v) => setAction(i, { ...a, teamId: v === NONE ? null : v })}
                      options={teamOptions}
                    />
                  ) : null}
                  {a.type === 'assign' ? (
                    <SelectField
                      id={`${id}-a${i}-user`}
                      label={t('flows.panel.person')}
                      value={a.userId ?? NONE}
                      onValueChange={(v) => setAction(i, { ...a, userId: v === NONE ? null : v })}
                      options={people}
                    />
                  ) : null}
                </li>
              );
            })}
          </ol>
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="self-start"
            disabled={actions.length >= LIMITS.actions}
            onClick={() => set({ actions: [...actions, blankAction('add_tags')] })}
          >
            <PlusIcon aria-hidden="true" />
            {t('flows.panel.addAction')}
          </Button>
        </fieldset>
      );
      break;
    case 'wait':
      body = (
        <DurationField
          id={`${id}-minutes`}
          label={t('flows.panel.waitFor')}
          hint={t('flows.panel.waitHint')}
          minutes={d.minutes ?? 60}
          units={units}
          unitLabel={t('flows.panel.unit')}
          onChange={(m) => set({ minutes: m })}
        />
      );
      break;
    case 'handoff':
      body = (
        <>
          <p className="text-xs text-muted-foreground">{t('flows.panel.handoffHint')}</p>
          {text(t('flows.panel.handoffText'), t('flows.panel.textHint', vars))}
          <SelectField
            id={`${id}-team`}
            label={t('flows.panel.team')}
            value={d.teamId ?? KEEP}
            onValueChange={(v) => set({ teamId: v === KEEP ? null : v })}
            options={[{ value: KEEP, label: t('flows.panel.keepTeam') }, ...choices.teams]}
          />
        </>
      );
      break;
    case 'assistant':
      body = <p className="text-sm text-muted-foreground">{t('flows.panel.assistantHint')}</p>;
      break;
    case 'end':
      body = (
        <CheckboxField
          id={`${id}-resolve`}
          label={t('flows.panel.resolve')}
          checked={d.resolve === true}
          onCheckedChange={(c) => set({ resolve: c })}
        />
      );
      break;
  }

  return (
    <div className="flex flex-col gap-4" data-testid="node-panel">
      <div className="flex items-center gap-2">
        <span className="flex size-7 items-center justify-center rounded-md bg-muted">
          <BlockIcon type={node.type} />
        </span>
        <h2 className="min-w-0 flex-1 truncate text-sm font-semibold">{name}</h2>
        <Button type="button" size="icon" variant="ghost" aria-label={t('flows.panel.close')} onClick={onClose}>
          <XIcon aria-hidden="true" />
        </Button>
      </div>
      {problems.length > 0 ? (
        <div role="alert" className="rounded-md border border-destructive/50 p-2 text-xs text-destructive">
          <p className="font-medium">{t('flows.panel.blockProblems')}</p>
          <ul className="list-disc pl-4">
            {problems.map((p) => (
              <li key={p}>{p}</li>
            ))}
          </ul>
        </div>
      ) : null}
      <fieldset disabled={disabled} className="flex flex-col gap-4">
        {body}
      </fieldset>
      {node.type !== 'start' ? (
        <div className="flex gap-2 border-t pt-3">
          <Button type="button" variant="outline" size="sm" disabled={disabled} onClick={onDuplicate}>
            <CopyIcon aria-hidden="true" />
            {t('flows.panel.duplicate')}
          </Button>
          <Button type="button" variant="outline" size="sm" disabled={disabled} onClick={onRemove}>
            <Trash2Icon aria-hidden="true" />
            {t('flows.panel.remove')}
          </Button>
        </div>
      ) : null}
    </div>
  );
}
