import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Field, FieldError, FieldLabel } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { PlusIcon, XIcon } from 'lucide-react';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import {
  type AttributeChanges,
  type AttributeDefinition,
  type AttributeModel,
  type AttributeType,
  keyFromName,
  keyProblem,
  LIMITS,
  type NewAttribute,
  TYPES,
} from '../../domain/attribute';
import { keyMessage } from '../view-models/messages';

interface OptionDraft {
  /** The id of an option that exists; empty for a new one. */
  id: string;
  label: string;
}

/**
 * Creates or edits a custom attribute (spec 0038 §4): the name proposes the key, which with the
 * type is fixed once created; a list edits its options. Props only: the page saves and passes the
 * server's messages back, translated.
 */
export function AttributeForm({
  model,
  editing,
  busy,
  error,
  serverErrors,
  inboxes,
  onCreate,
  onUpdate,
  onCancel,
}: {
  model: AttributeModel;
  /** The attribute being edited; undefined creates one. */
  editing?: AttributeDefinition;
  busy: boolean;
  error?: string;
  serverErrors: Record<string, string>;
  /** The inboxes of the company, for the scope of a required attribute (spec 0053). */
  inboxes: { id: string; name: string }[];
  onCreate: (fields: NewAttribute) => void;
  onUpdate: (changes: AttributeChanges) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const [name, setName] = useState(editing?.name ?? '');
  const [key, setKey] = useState(editing?.key ?? '');
  const [keyTouched, setKeyTouched] = useState(false);
  const [type, setType] = useState<AttributeType>(editing?.type ?? 'text');
  const [description, setDescription] = useState(editing?.description ?? '');
  const [options, setOptions] = useState<OptionDraft[]>(
    editing ? editing.options.map((o) => ({ id: o.id, label: o.label })) : [{ id: '', label: '' }],
  );
  const [checked, setChecked] = useState(false);
  const [required, setRequired] = useState(editing?.requiredToResolve ?? false);
  const [scope, setScope] = useState<string[]>(editing?.resolveInboxIds ?? []);
  const toggleInbox = (id: string, on: boolean) =>
    setScope((list) => (on ? [...list, id] : list.filter((x) => x !== id)));

  const trimmed = options.map((o) => ({ ...o, label: o.label.trim() })).filter((o) => o.label !== '');
  const problems = {
    name: name.trim() === '' ? t('common.fieldErrors.required') : undefined,
    key: editing ? undefined : ((p) => (p ? t(keyMessage(p)) : undefined))(keyProblem(model, key)),
    options: type === 'list' && trimmed.length === 0 ? t('attributes.errors.listNeedsOption') : undefined,
  };
  const shown = (field: keyof typeof problems) => (checked ? problems[field] : undefined) ?? serverErrors[field];

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setChecked(true);
    if (problems.name || problems.key || problems.options) return;
    if (editing) {
      onUpdate({
        name: name.trim(),
        description: description.trim(),
        options: type === 'list' ? trimmed.map((o) => (o.id ? { id: o.id, label: o.label } : { label: o.label })) : [],
        requiredToResolve: required,
        resolveInboxIds: required ? scope : [],
      });
    } else {
      onCreate({
        model,
        key,
        name: name.trim(),
        type,
        description: description.trim(),
        options: type === 'list' ? trimmed.map((o) => o.label) : [],
        requiredToResolve: model === 'conversation' && required,
        resolveInboxIds: model === 'conversation' && required ? scope : [],
      });
    }
  };

  const setOption = (i: number, label: string) =>
    setOptions((list) => list.map((o, j) => (j === i ? { ...o, label } : o)));

  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-4">
      {error ? <FormError>{error}</FormError> : null}
      <TextField
        id="attribute-name"
        label={t('attributes.form.name')}
        value={name}
        maxLength={LIMITS.name}
        error={shown('name')}
        onChange={(e) => {
          setName(e.target.value);
          if (!editing && !keyTouched) setKey(keyFromName(e.target.value));
        }}
      />
      <TextField
        id="attribute-key"
        label={t('attributes.form.key')}
        hint={t('attributes.form.keyHint')}
        value={key}
        maxLength={LIMITS.key}
        disabled={Boolean(editing)}
        className="font-mono"
        error={shown('key')}
        onChange={(e) => {
          setKeyTouched(true);
          setKey(e.target.value.toLowerCase());
        }}
      />
      <SelectField
        id="attribute-type"
        label={t('attributes.form.type')}
        value={type}
        disabled={Boolean(editing)}
        onValueChange={(v) => setType(v as AttributeType)}
        options={TYPES.map((x) => ({ value: x, label: t(`attributes.types.${x}`) }))}
      />
      {type === 'list' ? (
        <Field data-invalid={shown('options') ? true : undefined}>
          <FieldLabel htmlFor="attribute-option-0">{t('attributes.form.options')}</FieldLabel>
          <ul className="flex flex-col gap-2">
            {options.map((o, i) => (
              <li key={o.id || `new-${i}`} className="flex items-center gap-2">
                <Input
                  id={`attribute-option-${i}`}
                  aria-label={t('attributes.form.optionLabel', { n: i + 1 })}
                  value={o.label}
                  maxLength={LIMITS.option}
                  onChange={(e) => setOption(i, e.target.value)}
                />
                <Button
                  type="button"
                  size="icon"
                  variant="ghost"
                  aria-label={t('attributes.form.removeOption', { n: i + 1 })}
                  disabled={options.length === 1}
                  onClick={() => setOptions((list) => list.filter((_, j) => j !== i))}
                >
                  <XIcon aria-hidden="true" />
                </Button>
              </li>
            ))}
          </ul>
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="self-start"
            disabled={options.length >= LIMITS.options}
            onClick={() => setOptions((list) => [...list, { id: '', label: '' }])}
          >
            <PlusIcon aria-hidden="true" />
            {t('attributes.form.addOption')}
          </Button>
          <FieldError>{shown('options')}</FieldError>
        </Field>
      ) : null}
      <Field>
        <FieldLabel htmlFor="attribute-description">{t('attributes.form.description')}</FieldLabel>
        <Textarea
          id="attribute-description"
          value={description}
          maxLength={LIMITS.description}
          placeholder={t('attributes.form.descriptionHint')}
          onChange={(e) => setDescription(e.target.value)}
        />
      </Field>
      {model === 'conversation' ? (
        <div className="flex flex-col gap-2">
          <CheckboxField
            id="attribute-required"
            label={t('attributes.form.requiredToResolve')}
            checked={required}
            onCheckedChange={setRequired}
          />
          <p className="text-xs text-muted-foreground">{t('attributes.form.requiredHint')}</p>
          {required && inboxes.length > 0 ? (
            <fieldset className="flex flex-col gap-1 pl-6">
              <legend className="text-sm">{t('attributes.form.requiredInboxes')}</legend>
              <span className="text-xs text-muted-foreground">{t('attributes.form.requiredInboxesHint')}</span>
              {inboxes.map((i) => (
                <CheckboxField
                  key={i.id}
                  id={`attribute-required-${i.id}`}
                  label={i.name}
                  checked={scope.includes(i.id)}
                  onCheckedChange={(on) => toggleInbox(i.id, on)}
                />
              ))}
            </fieldset>
          ) : null}
        </div>
      ) : null}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={onCancel}>
          {t('attributes.form.cancel')}
        </Button>
        <Button type="submit" disabled={busy}>
          {editing
            ? busy
              ? t('attributes.form.saving')
              : t('attributes.form.save')
            : busy
              ? t('attributes.form.creating')
              : t('attributes.form.create')}
        </Button>
      </div>
    </form>
  );
}
