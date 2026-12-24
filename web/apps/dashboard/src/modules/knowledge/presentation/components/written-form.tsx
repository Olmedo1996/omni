import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Field, FieldDescription, FieldError, FieldLabel } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import {
  checkWritten,
  MAX_ANSWER,
  MAX_BODY,
  MAX_QUESTION,
  MAX_TITLE,
  type WrittenFields,
} from '../../domain/knowledge';

/**
 * The title and text of an article, or the question and answer of a FAQ, and whether to
 * publish it (spec 0041 §9). Props only: the page saves and passes the server's messages back.
 */
export function WrittenForm({
  kind,
  initial,
  busy,
  error,
  serverErrors,
  onSubmit,
  onCancel,
}: {
  kind: 'article' | 'faq';
  initial?: Omit<WrittenFields, 'kind'>;
  busy: boolean;
  error?: string;
  /** Field → message, already translated. */
  serverErrors: Record<string, string>;
  onSubmit: (fields: WrittenFields) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const [publish, setPublish] = useState(initial?.publish ?? true);
  const [local, setLocal] = useState<Record<string, string>>({});
  const errors = { ...serverErrors, ...local };
  const faq = kind === 'faq';

  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const data = new FormData(e.currentTarget);
    const fields: WrittenFields = {
      kind,
      title: String(data.get('title') ?? ''),
      body: String(data.get('body') ?? ''),
      publish,
    };
    const problems: Record<string, string> = {};
    for (const [field, p] of Object.entries(checkWritten(fields))) {
      problems[field] = p === 'required' ? t('common.fieldErrors.required') : t('common.fieldErrors.too_long');
    }
    setLocal(problems);
    if (Object.keys(problems).length === 0) onSubmit(fields);
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
      <TextField
        id="kb-title"
        name="title"
        label={faq ? t('knowledge.fields.question') : t('knowledge.fields.title')}
        defaultValue={initial?.title ?? ''}
        maxLength={faq ? MAX_QUESTION : MAX_TITLE}
        required
        error={errors.title}
      />
      <Field data-invalid={errors.body ? true : undefined}>
        <FieldLabel htmlFor="kb-body">{faq ? t('knowledge.fields.answer') : t('knowledge.fields.body')}</FieldLabel>
        <Textarea
          id="kb-body"
          name="body"
          rows={faq ? 5 : 12}
          defaultValue={initial?.body ?? ''}
          maxLength={faq ? MAX_ANSWER : MAX_BODY}
          aria-invalid={errors.body ? true : undefined}
        />
        {errors.body ? <FieldError>{errors.body}</FieldError> : null}
      </Field>
      <div className="flex flex-col gap-1">
        <CheckboxField
          id="kb-publish"
          label={t('knowledge.fields.publish')}
          checked={publish}
          onCheckedChange={setPublish}
        />
        <FieldDescription>{t('knowledge.fields.publishHint')}</FieldDescription>
      </div>
      {error ? <FormError message={error} /> : null}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onCancel}>
          {t('knowledge.cancel')}
        </Button>
        <Button type="submit" disabled={busy}>
          {t('knowledge.save')}
        </Button>
      </div>
    </form>
  );
}
