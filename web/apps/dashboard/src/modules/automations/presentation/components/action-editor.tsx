import { Button } from '@omni/ui/components/button';
import { Field, FieldLabel } from '@omni/ui/components/field';
import { Input } from '@omni/ui/components/input';
import { SelectField } from '@omni/ui/components/select-field';
import { Textarea } from '@omni/ui/components/textarea';
import { ArrowDownIcon, ArrowUpIcon, ListChecksIcon, XIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { MAX_OPTIONS_BODY, OptionsEditor } from '@/modules/conversations';

import {
  ACTION_TYPES,
  type Action,
  type ActionType,
  actionHasText,
  blankAction,
  LIMITS,
  PRIORITIES,
  type Priority,
  parseList,
  VARIABLES,
} from '../../domain/automation';
import type { Choices } from './condition-editor';

const NONE = '__none__';

/** One action of a rule: its type and the parameters of that type. */
export function ActionRow({
  id,
  index,
  count,
  action,
  choices,
  onChange,
  onMove,
  onRemove,
}: {
  id: string;
  index: number;
  count: number;
  action: Action;
  choices: Choices;
  onChange: (a: Action) => void;
  onMove: (delta: -1 | 1) => void;
  onRemove: () => void;
}) {
  const { t } = useTranslation();
  const [tags, setTags] = useState((action.tags ?? []).join(', '));
  return (
    <li className="flex flex-col gap-3 rounded-md border p-3">
      <div className="flex items-end gap-2">
        <div className="min-w-0 flex-1">
          <SelectField
            id={`${id}-type`}
            label={`${index + 1}. ${t('automations.form.actionType')}`}
            value={action.type}
            onValueChange={(v) => {
              setTags('');
              onChange(blankAction(v as ActionType));
            }}
            options={ACTION_TYPES.map((x) => ({ value: x, label: t(`automations.types.${x}`) }))}
          />
        </div>
        <Button
          type="button"
          size="icon"
          variant="ghost"
          disabled={index === 0}
          aria-label={t('automations.moveUp', { name: index + 1 })}
          onClick={() => onMove(-1)}
        >
          <ArrowUpIcon aria-hidden="true" />
        </Button>
        <Button
          type="button"
          size="icon"
          variant="ghost"
          disabled={index === count - 1}
          aria-label={t('automations.moveDown', { name: index + 1 })}
          onClick={() => onMove(1)}
        >
          <ArrowDownIcon aria-hidden="true" />
        </Button>
        <Button
          type="button"
          size="icon"
          variant="ghost"
          aria-label={t('automations.form.removeAction')}
          onClick={onRemove}
        >
          <XIcon aria-hidden="true" />
        </Button>
      </div>
      {actionHasText(action.type) ? (
        <Field>
          <FieldLabel htmlFor={`${id}-body`}>{t('automations.form.body')}</FieldLabel>
          <Textarea
            id={`${id}-body`}
            rows={3}
            maxLength={action.options ? MAX_OPTIONS_BODY : LIMITS.body}
            value={action.body ?? ''}
            aria-describedby={`${id}-vars`}
            onChange={(e) => onChange({ ...action, body: e.target.value })}
          />
          <span id={`${id}-vars`} className="text-xs text-muted-foreground">
            {t('automations.form.variablesHint')}{' '}
            {VARIABLES.map((v) => (
              <code key={v} className="mr-1 rounded bg-muted px-1">{`{{${v}}}`}</code>
            ))}
          </span>
        </Field>
      ) : null}
      {action.type === 'send_message' ? (
        action.options ? (
          <OptionsEditor
            id={`${id}-options`}
            items={action.options.items}
            listButton={action.options.listButton ?? ''}
            buttons={null}
            onChange={(items, listButton) =>
              onChange({ ...action, options: { items, ...(listButton ? { listButton } : {}) } })
            }
            onRemove={() => onChange({ ...action, options: null })}
          />
        ) : (
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="self-start"
            onClick={() =>
              onChange({
                ...action,
                body: (action.body ?? '').slice(0, MAX_OPTIONS_BODY),
                options: {
                  items: [
                    { title: '', description: '' },
                    { title: '', description: '' },
                  ],
                },
              })
            }
          >
            <ListChecksIcon aria-hidden="true" />
            {t('options.open')}
          </Button>
        )
      ) : null}
      {action.type === 'add_tags' || action.type === 'remove_tags' ? (
        <Field>
          <FieldLabel htmlFor={`${id}-tags`}>{t('automations.form.tags')}</FieldLabel>
          <Input
            id={`${id}-tags`}
            value={tags}
            aria-describedby={`${id}-tags-hint`}
            onChange={(e) => {
              setTags(e.target.value);
              onChange({ ...action, tags: parseList(e.target.value, LIMITS.tags) });
            }}
          />
          <span id={`${id}-tags-hint`} className="text-xs text-muted-foreground">
            {t('automations.form.tagsHint')}
          </span>
        </Field>
      ) : null}
      {action.type === 'set_priority' ? (
        <SelectField
          id={`${id}-priority`}
          label={t('automations.form.priority')}
          value={action.priority ?? 'none'}
          onValueChange={(v) => onChange({ ...action, priority: v as Priority })}
          options={PRIORITIES.map((p) => ({ value: p, label: t(`automations.priorities.${p}`) }))}
        />
      ) : null}
      {action.type === 'set_team' ? (
        <SelectField
          id={`${id}-team`}
          label={t('automations.form.team')}
          value={action.teamId ?? NONE}
          onValueChange={(v) => onChange({ ...action, teamId: v === NONE ? null : v })}
          options={[{ value: NONE, label: t('automations.form.teamNone') }, ...choices.teams]}
        />
      ) : null}
      {action.type === 'assign' ? (
        <SelectField
          id={`${id}-user`}
          label={t('automations.form.user')}
          value={action.userId ?? ''}
          placeholder={t('automations.form.pick')}
          onValueChange={(v) => onChange({ ...action, userId: v })}
          options={choices.people}
        />
      ) : null}
      {action.type === 'apply_sla' ? (
        <SelectField
          id={`${id}-policy`}
          label={t('automations.form.policy')}
          value={action.policyId ?? ''}
          placeholder={t('automations.form.pick')}
          onValueChange={(v) => onChange({ ...action, policyId: v })}
          options={choices.policies}
        />
      ) : null}
      {action.type === 'start_flow' ? (
        (choices.flows ?? []).length === 0 ? (
          <p className="text-muted-foreground text-xs">{t('flows.rule.none')}</p>
        ) : (
          <SelectField
            id={`${id}-flow`}
            label={t('flows.rule.flow')}
            value={action.flowId ?? ''}
            placeholder={t('flows.rule.choose')}
            onValueChange={(v) => onChange({ ...action, flowId: v })}
            options={choices.flows ?? []}
          />
        )
      ) : null}
      {action.type === 'ai_classify' ? (
        <p className="text-muted-foreground text-xs">{t('automations.form.aiClassifyHint')}</p>
      ) : null}
      {action.type === 'ai_assist' ? (
        <p className="text-muted-foreground text-xs">{t('automations.form.aiAssistHint')}</p>
      ) : null}
      {action.type === 'snooze' ? (
        <div className="grid gap-3 sm:grid-cols-2">
          <SelectField
            id={`${id}-snooze`}
            label={t('automations.form.snoozeFor')}
            value={action.until ?? 'hours'}
            onValueChange={(v) =>
              onChange(v === 'next_opening' ? { type: 'snooze', until: 'next_opening' } : { type: 'snooze', hours: 24 })
            }
            options={[
              { value: 'hours', label: t('automations.form.forHours') },
              { value: 'next_opening', label: t('automations.form.nextOpening') },
            ]}
          />
          {action.until ? null : (
            <Field>
              <FieldLabel htmlFor={`${id}-hours`}>{t('automations.form.hours')}</FieldLabel>
              <Input
                id={`${id}-hours`}
                type="number"
                min={1}
                max={720}
                value={action.hours ?? 1}
                onChange={(e) =>
                  onChange({ ...action, hours: Math.min(720, Math.max(1, Number(e.target.value) || 1)) })
                }
              />
            </Field>
          )}
        </div>
      ) : null}
    </li>
  );
}
