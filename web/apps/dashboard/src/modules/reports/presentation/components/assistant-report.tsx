import { useTranslation } from 'react-i18next';

import type { AssistantReport } from '../../domain/reports';
import { shareOf } from '../../domain/reports';
import { LiveStrip } from './live-strip';

/**
 * The AI assistant tab (spec 0048 §9): the attentions that started in the range, how many it
 * handed to the people and why, how many a person took, and how many ended without a handoff.
 */
export function AssistantReportView({ report }: { report: AssistantReport }) {
  const { t } = useTranslation();
  const pct = (n: number) => {
    const s = shareOf(n, report.attended);
    return s === null ? '' : t('reports.assistant.share', { share: s });
  };
  if (report.attended === 0) {
    return <p className="text-muted-foreground text-sm">{t('reports.assistant.empty')}</p>;
  }
  return (
    <div className="flex flex-col gap-4">
      <LiveStrip
        title={t('reports.assistant.title')}
        empty={t('reports.noValue')}
        items={[
          { key: 'attended', label: t('reports.assistant.attended'), value: report.attended },
          {
            key: 'without',
            label: t('reports.assistant.withoutHandoff'),
            value: report.withoutHandoff,
            hint: t('reports.assistant.withoutHandoffHint'),
          },
          { key: 'handed', label: t('reports.assistant.handedOff'), value: report.handedOff },
          {
            key: 'taken',
            label: t('reports.assistant.takenOver'),
            value: report.takenOver,
            hint: t('reports.assistant.takenOverHint'),
          },
        ]}
      />
      <p className="text-muted-foreground text-sm">
        {t('reports.assistant.summary', {
          without: pct(report.withoutHandoff),
          handed: pct(report.handedOff),
        })}
      </p>
      <section aria-labelledby="assistant-reasons" className="flex flex-col gap-2">
        <h2 id="assistant-reasons" className="font-medium text-sm">
          {t('reports.assistant.reasonsTitle')}
        </h2>
        {report.reasons.length === 0 ? (
          <p className="text-muted-foreground text-sm">{t('reports.assistant.noHandoffs')}</p>
        ) : (
          <table className="w-full max-w-lg text-sm">
            <thead>
              <tr className="border-b text-left text-muted-foreground">
                <th className="py-1 font-normal">{t('reports.assistant.reason')}</th>
                <th className="py-1 text-right font-normal">{t('reports.assistant.count')}</th>
              </tr>
            </thead>
            <tbody>
              {report.reasons.map((r) => (
                <tr key={r.reason} className="border-b last:border-0">
                  <td className="py-1">{t(`reports.assistant.reasons.${r.reason}`)}</td>
                  <td className="py-1 text-right tabular-nums">{r.count}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </section>
    </div>
  );
}
