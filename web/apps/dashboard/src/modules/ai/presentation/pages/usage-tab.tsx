import { Button } from '@omni/ui/components/button';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { ChevronLeftIcon, ChevronRightIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useCompanyMembers } from '@/modules/tenancy';

import { audioMinutes, shiftMonth, USAGE_GROUPS, type UsageGroup, type UsageGroupBy } from '../../domain/ai';
import { useAiUsage } from '../hooks/queries';
import { count, monthName, usd } from '../view-models/format';
import { Loading } from './loading';

/** What the company spent on AI in a month, by provider, model, feature or person (spec 0040 §9). */
export function UsageTab() {
  const { t, i18n } = useTranslation();
  const [month, setMonth] = useState<string | null>(null);
  const [group, setGroup] = useState<UsageGroupBy>('provider');
  const usage = useAiUsage(month, group);
  const members = useCompanyMembers().data ?? [];
  const current = usage.data?.month ?? month ?? '';

  const label = (g: UsageGroup) => {
    if (group === 'feature') return t(`ai.usage.featureNames.${g.key as 'rewrite'}`, { defaultValue: g.key });
    if (group !== 'user') return g.key;
    if (g.key === 'automation') return t('ai.usage.automation');
    if (g.key === 'deleted') return t('ai.usage.deleted');
    return members.find((m) => m.userId === g.key)?.displayName ?? t('ai.usage.unknownPerson');
  };
  const total = usage.data?.total;
  const max = Math.max(...(usage.data?.items ?? []).map((g) => g.costUsd), 0);
  // The minutes column shows only in a month with transcriptions (spec 0054).
  const audio = (usage.data?.items ?? []).some((g) => g.audioSeconds > 0);

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        <Button
          type="button"
          size="icon"
          variant="ghost"
          aria-label={t('ai.usage.previous')}
          disabled={current === ''}
          onClick={() => setMonth(shiftMonth(current, -1))}
        >
          <ChevronLeftIcon aria-hidden="true" />
        </Button>
        <span className="min-w-40 text-center font-medium capitalize">
          {current ? monthName(current, i18n.language) : ''}
        </span>
        <Button
          type="button"
          size="icon"
          variant="ghost"
          aria-label={t('ai.usage.next')}
          disabled={current === '' || month === null}
          onClick={() => setMonth(shiftMonth(current, 1))}
        >
          <ChevronRightIcon aria-hidden="true" />
        </Button>
        <div role="tablist" aria-label={t('ai.usage.by')} className="ml-auto flex gap-1 border-b">
          {USAGE_GROUPS.map((g) => (
            <button
              key={g}
              type="button"
              role="tab"
              aria-selected={group === g}
              onClick={() => setGroup(g)}
              className="-mb-px border-transparent border-b-2 px-3 py-1.5 text-sm aria-selected:border-primary aria-selected:font-medium"
            >
              {t(`ai.usage.groups.${g}`)}
            </button>
          ))}
        </div>
      </div>
      {usage.isPending ? (
        <Loading />
      ) : usage.isError ? (
        <div role="alert" className="flex flex-col items-start gap-2 text-sm">
          {t('ai.loadError')}
          <Button type="button" size="sm" variant="outline" onClick={() => void usage.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : (
        <>
          <div className="flex items-baseline gap-3">
            <span className="text-sm text-muted-foreground">{t('ai.usage.total')}</span>
            <span className="font-semibold text-2xl tabular-nums" data-testid="ai-usage-total">
              {usd(total?.costUsd ?? 0, i18n.language)}
            </span>
            <span className="text-sm text-muted-foreground">{t('ai.usage.calls', { count: total?.calls ?? 0 })}</span>
          </div>
          {total && total.estimated > 0 ? (
            <p className="text-xs text-muted-foreground">{t('ai.usage.estimated', { count: total.estimated })}</p>
          ) : null}
          {usage.data.items.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t('ai.usage.empty')}</p>
          ) : (
            <Table>
              <TableCaption className="sr-only">{t(`ai.usage.groups.${group}`)}</TableCaption>
              <TableHeader>
                <TableRow>
                  <TableHead scope="col">{t(`ai.usage.groups.${group}`)}</TableHead>
                  <TableHead scope="col" className="text-right">
                    {t('ai.usage.cost')}
                  </TableHead>
                  <TableHead scope="col" className="text-right">
                    {t('ai.usage.callsHead')}
                  </TableHead>
                  <TableHead scope="col" className="text-right">
                    {t('ai.usage.failedHead')}
                  </TableHead>
                  <TableHead scope="col" className="text-right">
                    {t('ai.usage.tokens')}
                  </TableHead>
                  {audio ? (
                    <TableHead scope="col" className="text-right">
                      {t('ai.usage.minutes')}
                    </TableHead>
                  ) : null}
                </TableRow>
              </TableHeader>
              <TableBody>
                {usage.data.items.map((g) => (
                  <TableRow key={g.key}>
                    <TableCell>
                      <span className="block">{label(g)}</span>
                      <span className="mt-1 block h-1.5 rounded-full bg-muted" aria-hidden="true">
                        <span
                          className="block h-full rounded-full bg-primary"
                          style={{ width: `${max > 0 ? (g.costUsd / max) * 100 : 0}%` }}
                        />
                      </span>
                    </TableCell>
                    <TableCell className="text-right tabular-nums">{usd(g.costUsd, i18n.language)}</TableCell>
                    <TableCell className="text-right tabular-nums">{count(g.calls, i18n.language)}</TableCell>
                    <TableCell className="text-right tabular-nums">{count(g.failed, i18n.language)}</TableCell>
                    <TableCell className="text-right tabular-nums">
                      {count(g.inputTokens, i18n.language)} / {count(g.outputTokens, i18n.language)}
                    </TableCell>
                    {audio ? (
                      <TableCell className="text-right tabular-nums">
                        {count(audioMinutes(g.audioSeconds), i18n.language)}
                      </TableCell>
                    ) : null}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </>
      )}
    </div>
  );
}
