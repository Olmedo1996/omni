import { useTranslation } from 'react-i18next';

import { minutesFor, type Preview } from '../../domain/campaign';

/** How many the campaign reaches and why the rest are left out. Props only. */
export function ReachCard({ preview, loading, rate }: { preview?: Preview; loading: boolean; rate: number }) {
  const { t } = useTranslation();
  return (
    <section aria-live="polite" className="flex flex-col gap-2 rounded-lg border bg-muted/30 p-3 text-sm">
      <h3 className="font-medium">{t('campaigns.editor.counts.title')}</h3>
      {!preview ? (
        <p className="text-muted-foreground">{t('campaigns.editor.counts.loading')}</p>
      ) : (
        <>
          <p className="text-lg font-semibold">
            {t('campaigns.editor.counts.receivers', { count: preview.receivers })}
          </p>
          <p className="text-muted-foreground">{t('campaigns.editor.counts.total', { count: preview.total })}</p>
          <ul className="flex flex-wrap gap-x-4 gap-y-1 text-muted-foreground">
            {preview.revoked > 0 ? <li>{t('campaigns.editor.counts.revoked', { count: preview.revoked })}</li> : null}
            {preview.unknown > 0 ? <li>{t('campaigns.editor.counts.unknown', { count: preview.unknown })}</li> : null}
            {preview.noPhone > 0 ? <li>{t('campaigns.editor.counts.noPhone', { count: preview.noPhone })}</li> : null}
            {preview.noEmail > 0 ? <li>{t('campaigns.editor.counts.noEmail', { count: preview.noEmail })}</li> : null}
            {preview.blocked > 0 ? <li>{t('campaigns.editor.counts.blocked', { count: preview.blocked })}</li> : null}
          </ul>
          {preview.receivers > 0 ? (
            <p className="text-muted-foreground">
              {t('campaigns.editor.counts.duration', { count: minutesFor(preview.receivers, rate) })}
            </p>
          ) : null}
          {loading ? <p className="text-xs text-muted-foreground">{t('campaigns.editor.counts.loading')}</p> : null}
        </>
      )}
    </section>
  );
}
