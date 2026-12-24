import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Field, FieldDescription, FieldError, FieldLabel } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { TextField } from '@omni/ui/components/text-field';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { checkPdf, MAX_TITLE } from '../../domain/knowledge';

/** What a person sends for a PDF: the file, and for a new one an optional title and whether to publish. */
export interface PdfFields {
  file: File;
  title: string;
  publish: boolean;
}

/**
 * Uploads a PDF to the base, or another file for one already there (spec 0041 §18). Omni keeps
 * its text, not the file. Props only: the page sends it and passes the server's messages back.
 */
export function PdfForm({
  replacing,
  busy,
  error,
  serverErrors,
  onSubmit,
  onCancel,
}: {
  /** The file name of the PDF being replaced, or null for a new one. */
  replacing: string | null;
  busy: boolean;
  error?: string;
  /** Field → message, already translated. */
  serverErrors: Record<string, string>;
  onSubmit: (fields: PdfFields) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const [publish, setPublish] = useState(true);
  const [local, setLocal] = useState<string | undefined>();
  const fileError = local ?? serverErrors.file;

  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    // Read from the inputs, not a FormData of the form: the file goes into its own FormData.
    const els = e.currentTarget.elements;
    const input = els.namedItem('file');
    const titleInput = els.namedItem('title');
    const title = titleInput instanceof HTMLInputElement ? titleInput.value : '';
    const file = input instanceof HTMLInputElement ? (input.files?.[0] ?? null) : null;
    const p = checkPdf(file);
    const message =
      p === null
        ? undefined
        : p === 'required'
          ? t('knowledge.pdf.required')
          : p === 'not_pdf'
            ? t('knowledge.pdf.problems.not_pdf')
            : t('knowledge.pdf.problems.too_large');
    setLocal(message);
    if (file && !message) onSubmit({ file, title, publish });
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
      {replacing ? (
        <p className="text-sm text-muted-foreground">{t('knowledge.pdf.replacing', { name: replacing })}</p>
      ) : null}
      <Field data-invalid={fileError ? true : undefined}>
        <FieldLabel htmlFor="kb-pdf-file">{t('knowledge.pdf.file')}</FieldLabel>
        <Input
          id="kb-pdf-file"
          name="file"
          type="file"
          accept="application/pdf,.pdf"
          aria-invalid={fileError ? true : undefined}
          aria-describedby="kb-pdf-hint"
        />
        <FieldDescription id="kb-pdf-hint">{t('knowledge.pdf.fileHint')}</FieldDescription>
        {fileError ? <FieldError>{fileError}</FieldError> : null}
      </Field>
      {replacing ? null : (
        <>
          <TextField
            id="kb-pdf-title"
            name="title"
            label={t('knowledge.pdf.title')}
            hint={t('knowledge.pdf.titleHint')}
            maxLength={MAX_TITLE}
            error={serverErrors.title}
          />
          <div className="flex flex-col gap-1">
            <CheckboxField
              id="kb-pdf-publish"
              label={t('knowledge.fields.publish')}
              checked={publish}
              onCheckedChange={setPublish}
            />
            <FieldDescription>{t('knowledge.fields.publishHint')}</FieldDescription>
          </div>
        </>
      )}
      {error ? <FormError message={error} /> : null}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onCancel}>
          {t('knowledge.cancel')}
        </Button>
        <Button type="submit" disabled={busy}>
          {busy ? t('knowledge.pdf.reading') : replacing ? t('knowledge.pdf.replace') : t('knowledge.pdf.upload')}
        </Button>
      </div>
    </form>
  );
}
