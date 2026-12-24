import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { TextField } from '@omni/ui/components/text-field';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { checkUrl, MAX_URL } from '../../domain/knowledge';

/** The address of a web page to add (spec 0041 §9). Props only. */
export function PageForm({
  busy,
  error,
  serverErrors,
  onSubmit,
  onCancel,
}: {
  busy: boolean;
  error?: string;
  serverErrors: Record<string, string>;
  onSubmit: (url: string) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const [local, setLocal] = useState<string | undefined>();

  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const url = String(new FormData(e.currentTarget).get('url') ?? '');
    const p = checkUrl(url);
    const message =
      p === null ? undefined : p === 'required' ? t('common.fieldErrors.required') : t('knowledge.fields.urlInvalid');
    setLocal(message);
    if (!message) onSubmit(url);
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
      <TextField
        id="kb-url"
        name="url"
        type="url"
        inputMode="url"
        label={t('knowledge.fields.url')}
        hint={t('knowledge.fields.urlHint')}
        placeholder={t('knowledge.fields.urlPlaceholder')}
        maxLength={MAX_URL}
        required
        error={local ?? serverErrors.url}
      />
      {error ? <FormError message={error} /> : null}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="ghost" onClick={onCancel}>
          {t('knowledge.cancel')}
        </Button>
        <Button type="submit" disabled={busy}>
          {t('knowledge.add')}
        </Button>
      </div>
    </form>
  );
}
