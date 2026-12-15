import { Button } from '@omni/ui/components/button';
import { Field, FieldLabel } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { ArrowDownIcon, ArrowUpIcon, PlusIcon, XIcon } from 'lucide-react';
import { type FormEvent, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import {
  ACTION_TYPES,
  type ActionType,
  type AssignTo,
  actionHasText,
  MAX_ACTION_TAGS,
  MAX_ACTIONS,
  MAX_BODY,
  MAX_MACRO_NAME,
  type MacroAction,
  type MacroFields,
  PRIORITIES,
  type Priority,
  type Scope,
} from '../../domain/reply';
import { insertAtCaret, VariablePicker } from './variable-picker';

export interface Option {
  value: string;
  label: string;
}

/** A fresh action of a type, with its default parameters. */
function blank(type: ActionType): MacroAction {
  switch (type) {
    case 'send_message':
    case 'add_note':
      return { type, body: '' };
    case 'add_tags':
    case 'remove_tags':
      return { type, tags: [] };
    case 'set_priority':
      return { type, priority: 'none' };
    case 'set_team':
      return { type, teamId: null };
    case 'assign':
      return { type, to: 'me' };
    case 'resolve':
      return { type };
  }
}

/** Tags written as «a, b, c», trimmed and without empties. */
const parseTags = (s: string) =>
  s
    .split(',')
    .map((x) => x.trim())
    .filter(Boolean)
    .slice(0, MAX_ACTION_TAGS);

const NONE = '__none__';

function ActionRow({
  index,
  action,
  count,
  teams,
  members,
  onChange,
  onMove,
  onRemove,
}: {
  index: number;
  action: MacroAction;
  count: number;
  teams: readonly Option[];
  members: readonly Option[];
  onChange: (a: MacroAction) => void;
  onMove: (delta: -1 | 1) => void;
  onRemove: () => void;
}) {
  const { t } = useTranslation();
  const area = useRef<HTMLTextAreaElement>(null);
  const [tagsText, setTagsText] = useState((action.tags ?? []).join(', '));
  const id = `macro-action-${index}`;
  return (
    <li className="flex flex-col gap-3 rounded-md border p-3">
      <div className="flex items-end gap-2">
        <div className="min-w-0 flex-1">
          <SelectField
            id={`${id}-type`}
            label={`${index + 1}. ${t('replies.macros.actionType')}`}
            value={action.type}
            onValueChange={(v) => {
              const next = blank(v as ActionType);
              setTagsText('');
              onChange(next);
            }}
            options={ACTION_TYPES.map((x) => ({ value: x, label: t(`replies.macros.types.${x}`) }))}
          />
        </div>
        <Button
          type="button"
          size="icon"
          variant="ghost"
          disabled={index === 0}
          aria-label={t('replies.macros.moveUp')}
          onClick={() => onMove(-1)}
        >
          <ArrowUpIcon aria-hidden="true" />
        </Button>
        <Button
          type="button"
          size="icon"
          variant="ghost"
          disabled={index === count - 1}
          aria-label={t('replies.macros.moveDown')}
          onClick={() => onMove(1)}
        >
          <ArrowDownIcon aria-hidden="true" />
        </Button>
        <Button
          type="button"
          size="icon"
          variant="ghost"
          aria-label={t('replies.macros.removeAction')}
          onClick={onRemove}
        >
          <XIcon aria-hidden="true" />
        </Button>
      </div>
      {actionHasText(action.type) ? (
        <Field>
          <FieldLabel htmlFor={`${id}-body`}>{t('replies.settings.body')}</FieldLabel>
          <Textarea
            ref={area}
            id={`${id}-body`}
            rows={3}
            maxLength={MAX_BODY}
            value={action.body ?? ''}
            onChange={(e) => onChange({ ...action, body: e.target.value })}
          />
          <VariablePicker
            onPick={(token) => onChange({ ...action, body: insertAtCaret(area.current, action.body ?? '', token) })}
          />
        </Field>
      ) : null}
      {action.type === 'add_tags' || action.type === 'remove_tags' ? (
        <Field>
          <FieldLabel htmlFor={`${id}-tags`}>{t(`replies.macros.types.${action.type}`)}</FieldLabel>
          <Input
            id={`${id}-tags`}
            value={tagsText}
            aria-describedby={`${id}-tags-hint`}
            onChange={(e) => {
              setTagsText(e.target.value);
              onChange({ ...action, tags: parseTags(e.target.value) });
            }}
          />
          <span id={`${id}-tags-hint`} className="text-xs text-muted-foreground">
            {t('replies.macros.tagsHint')}
          </span>
        </Field>
      ) : null}
      {action.type === 'set_priority' ? (
        <SelectField
          id={`${id}-priority`}
          label={t('replies.macros.types.set_priority')}
          value={action.priority ?? 'none'}
          onValueChange={(v) => onChange({ ...action, priority: v as Priority })}
          options={PRIORITIES.map((p) => ({ value: p, label: t(`replies.macros.priorities.${p}`) }))}
        />
      ) : null}
      {action.type === 'set_team' ? (
        <SelectField
          id={`${id}-team`}
          label={t('replies.macros.types.set_team')}
          value={action.teamId ?? NONE}
          onValueChange={(v) => onChange({ ...action, teamId: v === NONE ? null : v })}
          options={[{ value: NONE, label: t('replies.macros.teamNone') }, ...teams]}
        />
      ) : null}
      {action.type === 'assign' ? (
        <div className="grid gap-3 sm:grid-cols-2">
          <SelectField
            id={`${id}-to`}
            label={t('replies.macros.types.assign')}
            value={action.to ?? 'me'}
            onValueChange={(v) =>
              onChange(
                v === 'user' ? { type: 'assign', to: 'user', userId: null } : { type: 'assign', to: v as AssignTo },
              )
            }
            options={(['me', 'user', 'nobody'] as const).map((x) => ({
              value: x,
              label: t(`replies.macros.assignTo.${x}`),
            }))}
          />
          {action.to === 'user' ? (
            <SelectField
              id={`${id}-user`}
              label={t('replies.macros.userPick')}
              value={action.userId ?? ''}
              placeholder={t('replies.macros.userPick')}
              onValueChange={(v) => onChange({ ...action, userId: v })}
              options={members}
            />
          ) : null}
        </div>
      ) : null}
    </li>
  );
}

/** Name, scope and the ordered actions of a macro (spec 0024 §9). */
export function MacroForm({
  initial,
  scopes,
  teams,
  members,
  busy,
  error,
  nameError,
  onSubmit,
  onCancel,
}: {
  initial?: MacroFields;
  scopes: readonly Scope[];
  teams: readonly Option[];
  members: readonly Option[];
  busy: boolean;
  error?: string;
  nameError?: string;
  onSubmit: (fields: MacroFields) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const [scope, setScope] = useState<Scope>(initial?.scope ?? scopes[0] ?? 'personal');
  const [name, setName] = useState(initial?.name ?? '');
  // Each row keeps a stable key so moving it keeps its own state.
  const nextKey = useRef(0);
  const keyed = (a: MacroAction) => ({ key: nextKey.current++, action: a });
  const [rows, setRows] = useState(() => (initial?.actions ?? [blank('send_message')]).map(keyed));

  const move = (i: number, delta: -1 | 1) =>
    setRows((r) => {
      const next = [...r];
      const [row] = next.splice(i, 1);
      if (row) next.splice(i + delta, 0, row);
      return next;
    });

  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const actions = rows.map((r) => r.action);
    // Resolve always goes last (spec 0024 §5.4).
    const ordered = [...actions.filter((a) => a.type !== 'resolve'), ...actions.filter((a) => a.type === 'resolve')];
    onSubmit({
      scope,
      name: name.trim(),
      actions: ordered.map((a) => (actionHasText(a.type) ? { ...a, body: (a.body ?? '').trim() } : a)),
    });
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
      {scopes.length > 1 && !initial ? (
        <SelectField
          id="macro-scope"
          label={t('replies.settings.scope')}
          value={scope}
          onValueChange={(v) => setScope(v as Scope)}
          options={scopes.map((s) => ({ value: s, label: t(`replies.scopes.${s}`) }))}
        />
      ) : null}
      <TextField
        id="macro-name"
        label={t('replies.macros.name')}
        value={name}
        maxLength={MAX_MACRO_NAME}
        required
        error={nameError}
        onChange={(e) => setName(e.target.value)}
      />
      <ol className="flex flex-col gap-3" aria-label={t('replies.macros.title')}>
        {rows.map((r, i) => (
          <ActionRow
            key={r.key}
            index={i}
            action={r.action}
            count={rows.length}
            teams={teams}
            members={members}
            onChange={(a) => setRows((all) => all.map((x) => (x.key === r.key ? { ...x, action: a } : x)))}
            onMove={(d) => move(i, d)}
            onRemove={() => setRows((all) => all.filter((x) => x.key !== r.key))}
          />
        ))}
      </ol>
      <p className="text-xs text-muted-foreground">{t('replies.macros.resolveLast')}</p>
      <Button
        type="button"
        variant="outline"
        className="self-start"
        disabled={rows.length >= MAX_ACTIONS}
        onClick={() => setRows((r) => [...r, keyed(blank('add_tags'))])}
      >
        <PlusIcon aria-hidden="true" />
        {t('replies.macros.addAction')}
      </Button>
      {error ? <FormError message={error} /> : null}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onCancel}>
          {t('replies.settings.cancel')}
        </Button>
        <Button type="submit" disabled={busy || rows.length === 0}>
          {busy ? t('replies.settings.saving') : t('replies.settings.save')}
        </Button>
      </div>
    </form>
  );
}
