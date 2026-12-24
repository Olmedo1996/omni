import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Field, FieldDescription, FieldError, FieldLabel } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { type FormEvent, useState } from 'react';

import { checkSettings, MAX_MESSAGE, type Settings, splitTags, TAG_RULES, type TagRule } from '../../domain/csat';

export interface CsatSettingsTexts {
  enabled: string;
  message: string;
  messageHint: string;
  messageDefault: string;
  preview: string;
  window: string;
  windowHint: string;
  tagRule: string;
  tagRules: Record<TagRule, string>;
  tags: string;
  tagsHint: string;
  rules: string;
  save: string;
  link: string;
}

interface Props {
  initial: Settings;
  texts: CsatSettingsTexts;
  busy: boolean;
  readOnly: boolean;
  error?: string;
  notice?: string;
  /** Problems the backend returned, by field; translated by the page. */
  serverErrors?: Partial<Record<'window' | 'tags' | 'message', string>>;
  /** Translates the form's own problems. */
  problemText: (field: 'window' | 'tags' | 'message', code: string) => string;
  onSubmit: (s: Settings) => void;
}

/** The survey of an inbox (spec 0042 §6): on or off, its text, the window and which conversations. */
export function CsatSettingsForm({
  initial,
  texts,
  busy,
  readOnly,
  error,
  notice,
  serverErrors,
  problemText,
  onSubmit,
}: Props) {
  const [enabled, setEnabled] = useState(initial.enabled);
  const [message, setMessage] = useState(initial.message);
  const [windowDays, setWindowDays] = useState(String(initial.windowDays));
  const [tagRule, setTagRule] = useState<TagRule>(initial.tagRule);
  const [tags, setTags] = useState(initial.tags.join(', '));
  const [problems, setProblems] = useState<Partial<Record<'window' | 'tags' | 'message', string>>>({});

  const build = (): Settings => ({
    enabled,
    message,
    windowDays: Number(windowDays),
    tagRule,
    tags: splitTags(tags),
    version: initial.version,
  });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const s = build();
    const found = checkSettings(s);
    const out: typeof problems = {};
    for (const [k, code] of Object.entries(found))
      out[k as keyof typeof out] = problemText(k as keyof typeof out, code);
    setProblems(out);
    if (Object.keys(out).length === 0) onSubmit(s);
  };

  const shown = { ...serverErrors, ...problems };
  const disabled = busy || readOnly;
  const previewText = message.trim() || texts.messageDefault;

  return (
    <form className="flex max-w-xl flex-col gap-4" onSubmit={submit} noValidate>
      <CheckboxField
        id="csat-enabled"
        label={texts.enabled}
        checked={enabled}
        onCheckedChange={setEnabled}
        disabled={disabled}
      />
      <Field data-invalid={shown.message ? true : undefined}>
        <FieldLabel htmlFor="csat-message">{texts.message}</FieldLabel>
        <Textarea
          id="csat-message"
          value={message}
          rows={3}
          maxLength={MAX_MESSAGE + 50}
          placeholder={texts.messageDefault}
          onChange={(e) => setMessage(e.target.value)}
          disabled={disabled}
          aria-describedby="csat-message-hint"
          aria-invalid={shown.message ? true : undefined}
        />
        <FieldDescription id="csat-message-hint">{texts.messageHint}</FieldDescription>
        <FieldError>{shown.message}</FieldError>
      </Field>
      <div className="flex flex-col gap-1 rounded-lg border bg-muted/40 p-3 text-sm">
        <span className="text-muted-foreground text-xs">{texts.preview}</span>
        <p className="whitespace-pre-wrap">{previewText}</p>
        <p className="break-all text-primary">{texts.link}</p>
      </div>
      <TextField
        id="csat-window"
        label={texts.window}
        hint={texts.windowHint}
        type="number"
        inputMode="numeric"
        min={1}
        max={90}
        value={windowDays}
        onChange={(e) => setWindowDays(e.target.value)}
        disabled={disabled}
        error={shown.window}
      />
      <SelectField
        id="csat-tag-rule"
        label={texts.tagRule}
        options={TAG_RULES.map((r) => ({ value: r, label: texts.tagRules[r] }))}
        value={tagRule}
        onValueChange={(v) => setTagRule(v as TagRule)}
        disabled={disabled}
      />
      {tagRule !== 'none' ? (
        <TextField
          id="csat-tags"
          label={texts.tags}
          hint={texts.tagsHint}
          value={tags}
          onChange={(e) => setTags(e.target.value)}
          disabled={disabled}
          error={shown.tags}
        />
      ) : null}
      <p className="text-muted-foreground text-sm">{texts.rules}</p>
      {error ? <FormError message={error} /> : null}
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      {readOnly ? null : (
        <div>
          <Button type="submit" disabled={busy}>
            {texts.save}
          </Button>
        </div>
      )}
    </form>
  );
}
