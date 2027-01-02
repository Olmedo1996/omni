import { Button } from '@omni/ui/components/button';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { Label } from '@omni/ui/components/label';
import { SectionCard } from '@omni/ui/components/section-card';
import { SelectField } from '@omni/ui/components/select-field';
import { Textarea } from '@omni/ui/components/textarea';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useTranslateMessage } from '@/shared/i18n/message';

import { MAX_SIGNATURE, SIGN_DEFAULTS, type SignDefault } from '../../domain/signature';
import { useSaveSignature } from '../hooks/mutations';
import { useSignature } from '../hooks/queries';
import { errorMessage, fieldErrors } from '../view-models/messages';

/**
 * Profile → signature (spec 0080): the text the composer adds below a reply, one per company,
 * and where it starts on. Shown only with an active company.
 */
export function SignatureSection({ enabled = true }: { enabled?: boolean }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const current = useSignature(enabled);
  const save = useSaveSignature();
  const [body, setBody] = useState('');
  const [defaultOn, setDefaultOn] = useState<SignDefault>('email');
  const loaded = current.data;
  useEffect(() => {
    if (!loaded) return;
    setBody(loaded.body);
    setDefaultOn(loaded.defaultOn);
  }, [loaded]);

  if (!enabled || !loaded) return null;
  const fields = fieldErrors(save.error);
  const changed = body.trim() !== loaded.body || defaultOn !== loaded.defaultOn;
  const tooLong = body.trim().length > MAX_SIGNATURE;
  return (
    <SectionCard title={t('replies.signature.title')}>
      <p className="text-sm text-muted-foreground">{t('replies.signature.description')}</p>
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (!changed || tooLong) return;
          save.mutate({ body, defaultOn });
        }}
      >
        <div className="flex flex-col gap-2">
          <Label htmlFor="signature-body">{t('replies.signature.body')}</Label>
          <Textarea
            id="signature-body"
            rows={4}
            value={body}
            placeholder={t('replies.signature.placeholder')}
            aria-invalid={tooLong || fields.body ? true : undefined}
            aria-describedby="signature-count"
            onChange={(e) => {
              setBody(e.target.value);
              save.reset();
            }}
          />
          <p id="signature-count" className="text-xs text-muted-foreground">
            {fields.body
              ? t(fields.body)
              : tooLong
                ? t('replies.signature.tooLong', { max: MAX_SIGNATURE })
                : t('replies.signature.length', { n: body.trim().length, max: MAX_SIGNATURE })}
          </p>
        </div>
        <SelectField
          id="signature-default"
          label={t('replies.signature.defaultOn')}
          value={defaultOn}
          onValueChange={(v) => {
            setDefaultOn(v as SignDefault);
            save.reset();
          }}
          options={SIGN_DEFAULTS.map((d) => ({ value: d, label: t(`replies.signature.defaults.${d}`) }))}
          error={fields.default_on ? t(fields.default_on) : undefined}
        />
        <div className="flex items-center gap-3">
          <Button type="submit" disabled={!changed || tooLong || save.isPending}>
            {save.isPending ? t('replies.signature.saving') : t('replies.signature.save')}
          </Button>
          {save.isSuccess && !changed ? (
            <FormStatus>
              {loaded.body === '' ? t('replies.signature.removed') : t('replies.signature.saved')}
            </FormStatus>
          ) : null}
        </div>
        <FormError message={save.error && !fields.body ? translate(errorMessage(save.error)) : undefined} />
      </form>
    </SectionCard>
  );
}
