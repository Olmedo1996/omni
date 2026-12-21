import { Button } from '@omni/ui/components/button';
import { Checkbox } from '@omni/ui/components/checkbox';
import { Input } from '@omni/ui/components/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@omni/ui/components/select';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { type AttributeDefinition, inputText, isEmpty, LIMITS, optionLabel, readInput } from '../../domain/attribute';
import { valueMessage } from '../view-models/messages';

/** A value as it reads in a panel; null when there is none. */
export function ValueText({ def, value }: { def: AttributeDefinition; value: unknown }) {
  const { t, i18n } = useTranslation();
  if (isEmpty(value)) return null;
  switch (def.type) {
    case 'checkbox':
      return value === true ? t('attributes.section.yes') : t('attributes.section.no');
    case 'list':
      return optionLabel(def, value) ?? String(value);
    case 'number':
      return typeof value === 'number' ? new Intl.NumberFormat(i18n.language).format(value) : String(value);
    case 'date': {
      const d = new Date(`${String(value)}T00:00:00Z`);
      if (Number.isNaN(d.getTime())) return String(value);
      return new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeZone: 'UTC' }).format(d);
    }
    case 'link':
      return (
        <a
          href={String(value)}
          target="_blank"
          rel="noopener noreferrer"
          className="break-all text-primary underline-offset-4 hover:underline"
        >
          {String(value)}
        </a>
      );
    default:
      return <span className="break-words">{String(value)}</span>;
  }
}

/**
 * The control of one attribute, by its type (spec 0038 §4): it checks the value before it saves
 * and shows the server's message next to it. Props only: the section saves.
 */
export function ValueEditor({
  def,
  value,
  busy,
  error,
  onSave,
  onCancel,
}: {
  def: AttributeDefinition;
  value: unknown;
  busy: boolean;
  /** The server's message, translated. */
  error?: string;
  onSave: (value: string | number | boolean | null) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const [text, setText] = useState(() => inputText(def, value));
  const [problem, setProblem] = useState<string | undefined>();
  const id = `attr-${def.model}-${def.key}`;
  const errorId = `${id}-error`;
  const shown = problem ?? error;

  const submit = (e?: FormEvent, override?: string) => {
    e?.preventDefault();
    const read = readInput(def, override ?? text);
    if ('problem' in read) {
      setProblem(t(valueMessage(read.problem)));
      return;
    }
    setProblem(undefined);
    onSave(read.value);
  };

  if (def.type === 'checkbox') {
    return (
      <div className="flex items-center gap-2">
        <Checkbox
          id={id}
          aria-label={def.name}
          checked={value === true}
          disabled={busy}
          onCheckedChange={(c) => onSave(c === true)}
        />
        {shown ? (
          <p id={errorId} role="alert" className="text-xs text-destructive">
            {shown}
          </p>
        ) : null}
      </div>
    );
  }

  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-2">
      {def.type === 'list' ? (
        <Select value={text} onValueChange={(v) => setText(v)}>
          <SelectTrigger
            id={id}
            aria-label={def.name}
            aria-invalid={shown ? true : undefined}
            aria-describedby={shown ? errorId : undefined}
            className="w-full"
          >
            <SelectValue placeholder={t('attributes.section.pick')} />
          </SelectTrigger>
          <SelectContent position="popper">
            {def.options.map((o) => (
              <SelectItem key={o.id} value={o.id}>
                {o.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      ) : (
        <Input
          id={id}
          aria-label={def.name}
          autoFocus
          type={def.type === 'date' ? 'date' : def.type === 'link' ? 'url' : 'text'}
          inputMode={def.type === 'number' ? 'decimal' : undefined}
          placeholder={def.type === 'link' ? t('attributes.section.linkPlaceholder') : undefined}
          maxLength={LIMITS.text}
          value={text}
          aria-invalid={shown ? true : undefined}
          aria-describedby={shown ? errorId : undefined}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Escape') {
              e.preventDefault();
              onCancel();
            }
          }}
        />
      )}
      {shown ? (
        <p id={errorId} role="alert" className="text-xs text-destructive">
          {shown}
        </p>
      ) : null}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" size="sm" disabled={busy}>
          {t('attributes.section.save')}
        </Button>
        <Button type="button" size="sm" variant="ghost" onClick={onCancel}>
          {t('attributes.section.cancel')}
        </Button>
        {!isEmpty(value) ? (
          <Button
            type="button"
            size="sm"
            variant="ghost"
            className="ml-auto"
            disabled={busy}
            onClick={() => submit(undefined, '')}
          >
            {t('attributes.section.clear')}
          </Button>
        ) : null}
      </div>
    </form>
  );
}
