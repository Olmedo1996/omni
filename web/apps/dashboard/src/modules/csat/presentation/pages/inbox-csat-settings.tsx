import { Skeleton } from '@omni/ui/components/skeleton';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { ValidationError } from '../../domain/errors';
import { CsatSettingsForm, type CsatSettingsTexts } from '../components/csat-settings-form';
import { useInboxCsat, useSaveInboxCsat } from '../hooks/queries';
import { errorKey, fieldKey } from '../view-models/messages';

loadLazyTexts();

/** The «Encuesta» tab of an inbox (spec 0042 §6). Admins only; read-only for an archived inbox. */
export function InboxCsatSettings({ inboxId, readOnly = false }: { inboxId: string; readOnly?: boolean }) {
  const { t } = useTranslation();
  const current = useInboxCsat(inboxId);
  const save = useSaveInboxCsat(inboxId);
  const [notice, setNotice] = useState('');

  if (current.isPending) return <Skeleton className="h-40 w-full" />;
  if (current.isError) {
    return (
      <p role="alert" className="text-sm">
        {t('csat.settings.loadError')}
      </p>
    );
  }

  const texts: CsatSettingsTexts = {
    enabled: t('csat.settings.enabled'),
    message: t('csat.settings.message'),
    messageHint: t('csat.settings.messageHint'),
    messageDefault: t('csat.settings.messageDefault'),
    preview: t('csat.settings.preview'),
    window: t('csat.settings.window'),
    windowHint: t('csat.settings.windowHint'),
    tagRule: t('csat.settings.tagRule'),
    tagRules: {
      none: t('csat.settings.tagRules.none'),
      any: t('csat.settings.tagRules.any'),
      none_of: t('csat.settings.tagRules.none_of'),
    },
    tags: t('csat.settings.tags'),
    tagsHint: t('csat.settings.tagsHint'),
    rules: t('csat.settings.rules'),
    save: t('csat.settings.save'),
    link: `${window.location.origin}/survey/…`,
  };

  const serverErrors: Partial<Record<'window' | 'tags' | 'message', string>> = {};
  if (save.error instanceof ValidationError) {
    for (const f of save.error.fields) {
      const field = f.field === 'window_days' ? 'window' : f.field;
      if (field === 'window' || field === 'tags' || field === 'message')
        serverErrors[field] = t(fieldKey(field, f.code));
    }
  }

  return (
    <section aria-labelledby="csat-settings-title" className="flex flex-col gap-3">
      <h2 id="csat-settings-title" className="text-base font-semibold">
        {t('csat.settings.title')}
      </h2>
      <p className="max-w-xl text-muted-foreground text-sm">{t('csat.settings.description')}</p>
      <CsatSettingsForm
        key={current.data.version}
        initial={current.data}
        texts={texts}
        busy={save.isPending}
        readOnly={readOnly}
        error={save.error && !(save.error instanceof ValidationError) ? t(errorKey(save.error)) : undefined}
        notice={notice}
        serverErrors={serverErrors}
        problemText={(field, code) => t(fieldKey(field, code))}
        onSubmit={(s) => {
          setNotice('');
          save.mutate(s, { onSuccess: () => setNotice(t('csat.settings.saved')) });
        }}
      />
    </section>
  );
}
