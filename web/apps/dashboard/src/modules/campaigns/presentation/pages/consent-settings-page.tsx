import { Button } from '@omni/ui/components/button';
import { FieldDescription, FieldLabel } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { SectionCard } from '@omni/ui/components/section-card';
import { Skeleton } from '@omni/ui/components/skeleton';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { type Keywords, parseWords } from '../../domain/campaign';
import { CampaignConflictError, CampaignValidationError } from '../../domain/errors';
import { useKeywords, useSaveKeywords } from '../hooks/queries';
import type { SettingsErrorKey } from '../view-models/labels';

loadLazyTexts();

/** Settings → Bajas y altas (spec 0059 §5.5): the words that change a contact's consent. */
export function ConsentSettingsPage() {
  const { t } = useTranslation();
  useDocumentTitle('campaigns.settings.title');
  const words = useKeywords();
  return (
    <PageContainer size="form">
      <PageHeader title={t('campaigns.settings.title')} description={t('campaigns.settings.description')} />
      {words.isPending ? (
        <Skeleton className="h-48" />
      ) : words.isError || !words.data ? (
        <FormError message={t('campaigns.settings.loadError')} />
      ) : (
        <WordsForm initial={words.data} version={words.data.version} />
      )}
    </PageContainer>
  );
}

/** The words as first read; later saves keep what the person typed and the newest version. */
function WordsForm({ initial, version }: { initial: Keywords; version: number }) {
  const { t } = useTranslation();
  const save = useSaveKeywords();
  const [optOut, setOptOut] = useState(initial.optOut.join(', '));
  const [optIn, setOptIn] = useState(initial.optIn.join(', '));
  const [outReply, setOutReply] = useState(initial.optOutReply);
  const [inReply, setInReply] = useState(initial.optInReply);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate({
      optOut: parseWords(optOut),
      optIn: parseWords(optIn),
      optOutReply: outReply.trim(),
      optInReply: inReply.trim(),
      version,
    });
  };
  const err = save.error;
  const code = err instanceof CampaignValidationError ? (err.fields[0]?.code ?? '') : '';
  const message: string = !err
    ? ''
    : err instanceof CampaignConflictError
      ? t('campaigns.settings.errors.conflict')
      : code === 'too_many' || code === 'too_long' || code === 'duplicate'
        ? t(`campaigns.settings.errors.${code satisfies SettingsErrorKey}`)
        : t('campaigns.settings.errors.generic');
  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <SectionCard title={t('campaigns.settings.optOutSection')}>
        <TextField
          id="consent-opt-out"
          label={t('campaigns.settings.optOut')}
          hint={t('campaigns.settings.optOutHint')}
          value={optOut}
          onChange={(e) => setOptOut(e.target.value)}
        />
        <div className="flex flex-col gap-1.5">
          <FieldLabel htmlFor="consent-opt-out-reply">{t('campaigns.settings.optOutReply')}</FieldLabel>
          <Textarea
            id="consent-opt-out-reply"
            value={outReply}
            maxLength={500}
            onChange={(e) => setOutReply(e.target.value)}
          />
          <FieldDescription>{t('campaigns.settings.optOutReplyHint')}</FieldDescription>
        </div>
      </SectionCard>
      <SectionCard title={t('campaigns.settings.optInSection')}>
        <TextField
          id="consent-opt-in"
          label={t('campaigns.settings.optIn')}
          hint={t('campaigns.settings.optInHint')}
          value={optIn}
          onChange={(e) => setOptIn(e.target.value)}
        />
        <div className="flex flex-col gap-1.5">
          <FieldLabel htmlFor="consent-opt-in-reply">{t('campaigns.settings.optInReply')}</FieldLabel>
          <Textarea
            id="consent-opt-in-reply"
            value={inReply}
            maxLength={500}
            onChange={(e) => setInReply(e.target.value)}
          />
          <FieldDescription>{t('campaigns.settings.optOutReplyHint')}</FieldDescription>
        </div>
      </SectionCard>
      {message ? <FormError message={message} /> : null}
      {save.isSuccess ? <FormStatus>{t('campaigns.settings.saved')}</FormStatus> : null}
      <Button type="submit" className="w-fit" disabled={save.isPending}>
        {save.isPending ? t('campaigns.settings.saving') : t('campaigns.settings.save')}
      </Button>
    </form>
  );
}
