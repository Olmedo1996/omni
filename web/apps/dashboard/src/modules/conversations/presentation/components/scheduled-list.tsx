import { Button } from '@omni/ui/components/button';
import { AlertCircleIcon, ClockIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { SCHEDULED_REASONS, type ScheduledMessage } from '../../domain/scheduled';

/**
 * The messages of the conversation waiting to go (spec 0083), above the composer: when each
 * goes and who wrote it. One that did not go stays, with the reason, until someone takes it off.
 */
export function ScheduledList({
  items,
  me,
  manager,
  people,
  dateText,
  onEdit,
  onCancel,
}: {
  items: readonly ScheduledMessage[];
  me: string | null;
  /** A supervisor or administrator changes and cancels anyone's. */
  manager: boolean;
  people?: ReadonlyMap<string, string>;
  dateText: (d: Date) => string;
  onEdit: (m: ScheduledMessage) => void;
  onCancel: (m: ScheduledMessage) => void;
}) {
  const { t } = useTranslation();
  if (items.length === 0) return null;
  return (
    <section aria-label={t('conversations.scheduled.list')} className="flex flex-col gap-1 border-t px-3 pt-2">
      <ul className="flex flex-col gap-1">
        {items.map((m) => {
          const mine = m.authorId === me;
          const waiting = m.status === 'pending';
          const who = mine
            ? t('conversations.scheduled.byYou')
            : (people?.get(m.authorId) ?? t('conversations.scheduled.bySomeone'));
          const known = SCHEDULED_REASONS.find((r) => r === m.reason);
          const reason: string = known
            ? t(`conversations.scheduled.reasons.${known}`)
            : t('conversations.scheduled.reasons.other');
          return (
            <li key={m.id} className="flex items-start gap-2 rounded-md bg-muted/60 px-2 py-1.5 text-sm">
              {waiting ? (
                <ClockIcon aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
              ) : (
                <AlertCircleIcon aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-destructive" />
              )}
              <div className="min-w-0 flex-1">
                <p className="text-xs text-muted-foreground">
                  {waiting
                    ? t('conversations.scheduled.goesAt', { date: dateText(m.sendAt), who })
                    : t('conversations.scheduled.didNotGo', { date: dateText(m.sendAt), reason })}
                </p>
                <p className="truncate">{m.body}</p>
              </div>
              {waiting && (mine || manager) ? (
                <>
                  <Button type="button" size="sm" variant="ghost" onClick={() => onEdit(m)}>
                    {t('conversations.scheduled.edit')}
                  </Button>
                  <Button type="button" size="sm" variant="ghost" onClick={() => onCancel(m)}>
                    {t('conversations.scheduled.cancelOne')}
                  </Button>
                </>
              ) : null}
              {waiting ? null : (
                <Button type="button" size="sm" variant="ghost" onClick={() => onCancel(m)}>
                  {t('conversations.scheduled.dismiss')}
                </Button>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}
