import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { useTranslation } from 'react-i18next';

import type { Run } from '../../domain/automation';

/** What a rule did, newest first: the outcome and each action's result (spec 0031 §9). */
export function RunsList({
  runs,
  hasMore,
  loadingMore,
  onMore,
  date,
}: {
  runs: readonly Run[];
  hasMore: boolean;
  loadingMore: boolean;
  onMore: () => void;
  date: (d: Date) => string;
}) {
  const { t } = useTranslation();
  if (runs.length === 0) return <p className="text-sm text-muted-foreground">{t('automations.runs.empty')}</p>;
  return (
    <div className="flex flex-col gap-2">
      <ul className="flex flex-col divide-y rounded-md border">
        {runs.map((r) => (
          <li key={r.id} className="flex flex-col gap-1 p-3 text-sm">
            <div className="flex flex-wrap items-center gap-2">
              <Badge variant={r.outcome === 'acted' ? 'default' : 'outline'}>
                {t(`automations.runs.outcomes.${r.outcome}`)}
              </Badge>
              <span>{t('automations.runs.conversation', { number: r.conversationNumber })}</span>
              {r.depth > 0 ? (
                <span className="text-muted-foreground">{t('automations.runs.chain', { depth: r.depth })}</span>
              ) : null}
              <time className="ml-auto text-xs text-muted-foreground" dateTime={r.createdAt.toISOString()}>
                {date(r.createdAt)}
              </time>
            </div>
            {r.actions.length > 0 ? (
              <ul className="text-xs text-muted-foreground">
                {r.actions.map((a) => (
                  <li key={a.index}>
                    {t(`automations.types.${a.type}`)}: {t(`automations.runs.results.${a.result}`)}
                    {a.reason ? ` (${t(`automations.runs.reasons.${a.reason as 'invalid'}`)})` : ''}
                  </li>
                ))}
              </ul>
            ) : null}
          </li>
        ))}
      </ul>
      {hasMore ? (
        <Button type="button" variant="ghost" size="sm" className="self-center" disabled={loadingMore} onClick={onMore}>
          {t('automations.runs.more')}
        </Button>
      ) : null}
    </div>
  );
}
