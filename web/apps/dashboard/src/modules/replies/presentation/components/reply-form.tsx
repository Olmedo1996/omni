import { Button } from '@omni/ui/components/button';
import { Field, FieldDescription, FieldError, FieldLabel } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { ListChecksIcon } from 'lucide-react';
import { type FormEvent, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { cleanOptions, MAX_OPTIONS_BODY, type OptionDraft, OptionsEditor, optionsReady } from '@/modules/conversations';

import {
  MAX_BODY,
  MAX_SHORTCUT,
  MAX_TITLE,
  type ReplyFields,
  render,
  type Scope,
  type Values,
} from '../../domain/reply';
import { insertAtCaret, VariablePicker } from './variable-picker';

/** Sample data for the preview of a text in settings. */
export const SAMPLE_VALUES: Values = {
  'contact.name': 'Ana María López',
  'contact.first_name': 'Ana',
  'contact.last_name': 'María López',
  'contact.email': 'ana@example.com',
  'contact.phone': '+54 11 5555-0000',
  'agent.name': 'Diego Pérez',
  'agent.first_name': 'Diego',
  'inbox.name': 'Soporte',
  'conversation.number': '42',
};

/** Shortcut, title, text and, for who manages shared ones, the scope (spec 0024 §9). */
export function ReplyForm({
  initial,
  startBody = '',
  scopes,
  busy,
  error,
  fieldErrors,
  onSubmit,
  onCancel,
}: {
  initial?: ReplyFields;
  /** The text a new reply starts with, such as a message saved from the thread (spec 0039). */
  startBody?: string;
  /** The scopes the person may choose; with one, there is nothing to choose. */
  scopes: readonly Scope[];
  busy: boolean;
  error?: string;
  fieldErrors: Record<string, string | undefined>;
  onSubmit: (fields: ReplyFields) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const [scope, setScope] = useState<Scope>(initial?.scope ?? scopes[0] ?? 'personal');
  const [body, setBody] = useState(initial?.body ?? startBody);
  const area = useRef<HTMLTextAreaElement>(null);
  // The choices for the contact (spec 0062); null for a reply of text alone.
  const [opts, setOpts] = useState<OptionDraft[] | null>(
    initial?.options ? initial.options.items.map((o) => ({ ...o })) : null,
  );
  const [listButton, setListButton] = useState(initial?.options?.listButton ?? '');
  const [optionsShown, setOptionsShown] = useState(false);
  const optionsId = useId();
  const optionsOk = opts === null || optionsReady(body, opts, listButton);
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (!optionsOk) {
      setOptionsShown(true);
      return;
    }
    const data = new FormData(e.currentTarget);
    onSubmit({
      scope,
      shortcut: String(data.get('shortcut') ?? '')
        .trim()
        .toLowerCase(),
      title: String(data.get('title') ?? '').trim(),
      body: body.trim(),
      options: opts ? cleanOptions(opts, listButton) : null,
    });
  };
  return (
    <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
      {scopes.length > 1 && !initial ? (
        <SelectField
          id="reply-scope"
          label={t('replies.settings.scope')}
          value={scope}
          onValueChange={(v) => setScope(v as Scope)}
          options={scopes.map((s) => ({ value: s, label: t(`replies.scopes.${s}`) }))}
        />
      ) : null}
      <TextField
        id="reply-shortcut"
        name="shortcut"
        label={t('replies.settings.shortcut')}
        hint={t('replies.settings.shortcutHint')}
        defaultValue={initial?.shortcut ?? ''}
        maxLength={MAX_SHORTCUT}
        autoComplete="off"
        required
        error={fieldErrors.shortcut}
      />
      <TextField
        id="reply-title"
        name="title"
        label={t('replies.settings.titleField')}
        defaultValue={initial?.title ?? ''}
        maxLength={MAX_TITLE}
        required
        error={fieldErrors.title}
      />
      <Field data-invalid={fieldErrors.body ? true : undefined}>
        <FieldLabel htmlFor="reply-body">{t('replies.settings.body')}</FieldLabel>
        <Textarea
          ref={area}
          id="reply-body"
          rows={5}
          value={body}
          maxLength={MAX_BODY}
          required
          aria-invalid={fieldErrors.body ? true : undefined}
          onChange={(e) => setBody(e.target.value)}
        />
        {fieldErrors.body ? <FieldError>{fieldErrors.body}</FieldError> : null}
        <VariablePicker onPick={(token) => setBody(insertAtCaret(area.current, body, token))} />
      </Field>
      {opts ? (
        <>
          <OptionsEditor
            id={optionsId}
            items={opts}
            listButton={listButton}
            buttons={null}
            strict={optionsShown}
            onChange={(items, button) => {
              setOpts(items);
              setListButton(button);
            }}
            onRemove={() => {
              setOpts(null);
              setListButton('');
            }}
          />
          {optionsShown && !optionsOk && [...body.trim()].length > MAX_OPTIONS_BODY ? (
            <p className="text-xs text-destructive">{t('options.problems.body', { max: MAX_OPTIONS_BODY })}</p>
          ) : null}
        </>
      ) : (
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="self-start"
          onClick={() =>
            setOpts([
              { title: '', description: '' },
              { title: '', description: '' },
            ])
          }
        >
          <ListChecksIcon aria-hidden="true" />
          {t('options.open')}
        </Button>
      )}
      {body.trim() !== '' ? (
        <Field>
          <FieldLabel>{t('replies.settings.previewTitle')}</FieldLabel>
          <FieldDescription className="whitespace-pre-wrap rounded-md border bg-muted/40 p-3 text-foreground">
            {render(body, SAMPLE_VALUES).text}
          </FieldDescription>
        </Field>
      ) : null}
      {error ? <FormError message={error} /> : null}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onCancel}>
          {t('replies.settings.cancel')}
        </Button>
        <Button type="submit" disabled={busy}>
          {busy ? t('replies.settings.saving') : t('replies.settings.save')}
        </Button>
      </div>
    </form>
  );
}
