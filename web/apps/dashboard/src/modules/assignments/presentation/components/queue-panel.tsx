import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { Link } from '@tanstack/react-router';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

import { formatDateTime } from '@/shared/i18n/format';

import type { AssignmentQueue } from '../../domain/assignment';
import { AvailabilityDot } from './availability-dot';

export interface QueuePanelProps {
  queue: AssignmentQueue;
  /** Name of a person of the company; empty while unknown. */
  personName: (userId: string) => string;
  /** The contact of a waiting conversation, by name. */
  renderContact: (contactId: string) => ReactNode;
  timeZone: string;
  refreshing: boolean;
  onRefresh: () => void;
}

/** Who can receive now and what waits, in the order it is handed out (spec 0027 §9). */
export function QueuePanel({ queue, personName, renderContact, timeZone, refreshing, onRefresh }: QueuePanelProps) {
  const { t, i18n } = useTranslation();
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3 text-sm">
        <span className="font-medium">{t('assignment.queue.waiting', { count: queue.waiting })}</span>
        <span className="text-muted-foreground">
          {queue.maxPerAgent === null
            ? t('assignment.queue.noLimit')
            : t('assignment.queue.limit', { max: queue.maxPerAgent })}
        </span>
        <Button type="button" variant="outline" size="sm" disabled={refreshing} onClick={onRefresh}>
          {t('assignment.queue.refresh')}
        </Button>
      </div>
      {queue.autoAssign ? null : <p className="text-muted-foreground">{t('assignment.queue.off')}</p>}
      <Table>
        <TableCaption className="text-left">{t('assignment.queue.people')}</TableCaption>
        <TableHeader>
          <TableRow>
            <TableHead scope="col">{t('assignment.queue.person')}</TableHead>
            <TableHead scope="col">{t('assignment.queue.status')}</TableHead>
            <TableHead scope="col">{t('assignment.queue.load')}</TableHead>
            <TableHead scope="col">{t('assignment.queue.receives')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {queue.members.map((m) => (
            <TableRow key={m.userId}>
              <TableCell className="font-medium">{personName(m.userId) || '…'}</TableCell>
              <TableCell>
                <span className="flex items-center gap-2">
                  <AvailabilityDot tone={m.status} />
                  {t(`common.availability.statuses.${m.status}`)}
                  <span className="text-muted-foreground text-xs">
                    {m.connected ? t('assignment.queue.connected') : t('assignment.queue.notConnected')}
                  </span>
                </span>
              </TableCell>
              <TableCell className="tabular-nums">
                {t('assignment.queue.loadValue', { inbox: m.activeInInbox, total: m.active })}
              </TableCell>
              <TableCell>{m.autoAssign ? t('assignment.queue.yes') : t('assignment.queue.no')}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {queue.items.length === 0 ? (
        <p className="text-muted-foreground">{t('assignment.queue.empty')}</p>
      ) : (
        <Table>
          <TableCaption className="text-left">{t('assignment.queue.conversations')}</TableCaption>
          <TableHeader>
            <TableRow>
              <TableHead scope="col">{t('assignment.queue.conversation')}</TableHead>
              <TableHead scope="col">{t('assignment.queue.since')}</TableHead>
              <TableHead scope="col">{t('assignment.queue.reason')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {queue.items.map((c) => (
              <TableRow key={c.id}>
                <TableCell>
                  <Link
                    to="/c/$conversationId"
                    params={{ conversationId: c.id }}
                    className="underline-offset-4 hover:underline"
                  >
                    #{c.number} {renderContact(c.contactId)}
                  </Link>
                </TableCell>
                <TableCell>
                  {c.waitingSince ? (
                    <time dateTime={c.waitingSince.toISOString()}>
                      {formatDateTime(c.waitingSince, i18n.language, timeZone)}
                    </time>
                  ) : null}
                </TableCell>
                <TableCell>
                  {c.waitingReason ? (
                    <Badge variant="outline">{t(`assignment.waiting.${c.waitingReason}`)}</Badge>
                  ) : (
                    <span className="text-muted-foreground">{t('assignment.queue.unknownReason')}</span>
                  )}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {queue.waiting > queue.items.length ? (
        <p className="text-muted-foreground text-sm">{t('assignment.queue.more', { shown: queue.items.length })}</p>
      ) : null}
    </div>
  );
}
