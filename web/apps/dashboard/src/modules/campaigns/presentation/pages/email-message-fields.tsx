import { Button } from '@omni/ui/components/button';
import { Field, FieldDescription, FieldError, FieldLabel } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { useRef } from 'react';
import { useTranslation } from 'react-i18next';

import { BODY_MAX, CONTACT_FIELDS, insertField, mailPreview, SUBJECT_MAX, unknownFields } from '../../domain/campaign';

type Target = 'subject' | 'body';

/**
 * The subject and text of an email campaign (spec 0059 PR 2), with buttons that put a contact
 * field where the cursor is, a warning for a field contacts do not have, and the preview.
 */
export function EmailMessageFields({
  subject,
  body,
  onChange,
  fieldLabel,
  subjectError,
  bodyError,
}: {
  subject: string;
  body: string;
  onChange: (patch: { emailSubject?: string; emailBody?: string }) => void;
  fieldLabel: (field: string) => string;
  subjectError?: string;
  bodyError?: string;
}) {
  const { t } = useTranslation();
  const subjectRef = useRef<HTMLInputElement>(null);
  const bodyRef = useRef<HTMLTextAreaElement>(null);
  // The field the buttons write into: the last one that had the cursor, the text by default.
  const target = useRef<Target>('body');

  const insert = (field: string) => {
    const isSubject = target.current === 'subject';
    const el = isSubject ? subjectRef.current : bodyRef.current;
    const text = isSubject ? subject : body;
    const out = insertField(text, field, el?.selectionStart ?? undefined);
    onChange(isSubject ? { emailSubject: out.text } : { emailBody: out.text });
    requestAnimationFrame(() => {
      el?.focus();
      el?.setSelectionRange(out.cursor, out.cursor);
    });
  };

  const unknown = [...new Set([...unknownFields(subject), ...unknownFields(body)])];
  return (
    <>
      <TextField
        ref={subjectRef}
        id="campaign-subject"
        label={t('campaigns.editor.subject')}
        hint={t('campaigns.editor.subjectHint')}
        value={subject}
        maxLength={SUBJECT_MAX}
        onFocus={() => {
          target.current = 'subject';
        }}
        onChange={(e) => onChange({ emailSubject: e.target.value })}
        error={subjectError}
      />
      <Field data-invalid={bodyError ? true : undefined}>
        <FieldLabel htmlFor="campaign-body">{t('campaigns.editor.body')}</FieldLabel>
        <Textarea
          ref={bodyRef}
          id="campaign-body"
          rows={8}
          className="min-h-40"
          value={body}
          maxLength={BODY_MAX}
          aria-invalid={bodyError ? true : undefined}
          aria-describedby={['campaign-body-hint', bodyError ? 'campaign-body-error' : ''].filter(Boolean).join(' ')}
          onFocus={() => {
            target.current = 'body';
          }}
          onChange={(e) => onChange({ emailBody: e.target.value })}
        />
        <FieldDescription id="campaign-body-hint">{t('campaigns.editor.bodyHint')}</FieldDescription>
        <FieldError id="campaign-body-error">{bodyError}</FieldError>
      </Field>
      <fieldset className="flex flex-col gap-2">
        <legend className="text-sm font-medium">{t('campaigns.editor.insertField')}</legend>
        <p className="text-sm text-muted-foreground">{t('campaigns.editor.insertFieldHint')}</p>
        <div className="flex flex-wrap gap-2">
          {CONTACT_FIELDS.map((f) => (
            <Button
              key={f}
              type="button"
              size="sm"
              variant="outline"
              // Keep the cursor of the field being written in.
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => insert(f)}
            >
              {fieldLabel(f)}
            </Button>
          ))}
        </div>
      </fieldset>
      {unknown.length > 0 ? (
        <FormError
          message={t('campaigns.editor.unknownFields', { fields: unknown.map((f) => `{{${f}}}`).join(', ') })}
        />
      ) : null}
      {subject.trim() || body.trim() ? (
        <div className="flex flex-col gap-1">
          <span className="text-sm font-medium">{t('campaigns.editor.preview')}</span>
          <div className="max-w-prose rounded-lg bg-muted/60 p-3 text-sm">
            <p className="font-medium">{mailPreview(subject, fieldLabel)}</p>
            <p className="mt-2 whitespace-pre-wrap">{mailPreview(body, fieldLabel)}</p>
            <p className="mt-3 border-t pt-2 text-xs text-muted-foreground">{t('campaigns.editor.footer')}</p>
          </div>
        </div>
      ) : null}
    </>
  );
}
