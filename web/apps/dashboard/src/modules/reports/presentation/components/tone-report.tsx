import { useTranslation } from 'react-i18next';

import type { ToneReport } from '../../domain/reports';
import { shareOf } from '../../domain/reports';
import { formatDuration } from '../view-models/format';
import { LiveStrip } from './live-strip';

/**
 * The customer tone tab (spec 0076): the conversations created in the range by the tone the AI
 * last read, how many of each are resolved and how fast they got a first reply, and the
 * priorities the AI raised for the tone.
 */
export function ToneReportView({ report }: { report: ToneReport }) {
  const { t } = useTranslation();
  if (report.conversations === 0) {
    return <p className="text-muted-foreground text-sm">{t('reports.tone.empty')}</p>;
  }
  const count = (tone: string) => report.groups.find((g) => g.tone === tone)?.conversations ?? 0;
  const read = report.conversations - count('unread');
  return (
    <div className="flex flex-col gap-4">
      <LiveStrip
        title={t('reports.tone.title')}
        empty={t('reports.noValue')}
        items={[
          { key: 'conversations', label: t('reports.tone.conversations'), value: report.conversations },
          { key: 'read', label: t('reports.tone.read'), value: read, hint: t('reports.tone.readHint') },
          {
            key: 'attention',
            label: t('reports.tone.attention'),
            value: count('urgent') + count('negative'),
            hint: t('reports.tone.attentionHint'),
          },
          {
            key: 'raises',
            label: t('reports.tone.raises'),
            value: report.priorityRaises,
            hint: t('reports.tone.raisesHint'),
          },
        ]}
      />
      <section aria-labelledby="tone-groups" className="flex flex-col gap-2">
        <h2 id="tone-groups" className="font-medium text-sm">
          {t('reports.tone.groupsTitle')}
        </h2>
        <table className="w-full max-w-2xl text-sm">
          <thead>
            <tr className="border-b text-left text-muted-foreground">
              <th className="py-1 font-normal">{t('reports.tone.group')}</th>
              <th className="py-1 text-right font-normal">{t('reports.tone.conversations')}</th>
              <th className="py-1 text-right font-normal">{t('reports.tone.resolved')}</th>
              <th className="py-1 text-right font-normal">{t('reports.tone.firstReply')}</th>
            </tr>
          </thead>
          <tbody>
            {report.groups.map((g) => {
              const share = shareOf(g.resolved, g.conversations);
              return (
                <tr key={g.tone} className="border-b last:border-0">
                  <td className="py-1">{t(`reports.tone.groups.${g.tone}`)}</td>
                  <td className="py-1 text-right tabular-nums">{g.conversations}</td>
                  <td className="py-1 text-right tabular-nums">
                    {g.conversations === 0
                      ? t('reports.noValue')
                      : share === null
                        ? g.resolved
                        : t('reports.tone.resolvedShare', { count: g.resolved, share })}
                  </td>
                  <td className="py-1 text-right tabular-nums">{formatDuration(g.replySeconds, t)}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </section>
    </div>
  );
}
