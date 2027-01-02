import type { Message } from '@/shared/i18n/message';

import type { Notice } from '../../domain/notification';

const UNITS: [Intl.RelativeTimeFormatUnit, number][] = [
  ['day', 86_400_000],
  ['hour', 3_600_000],
  ['minute', 60_000],
];

/** How long ago, in one short unit ("3 h"); under a minute it is "now". */
export function ageText(date: Date, now: Date, locale: string): string {
  const elapsed = Math.max(0, now.getTime() - date.getTime());
  const formatter = new Intl.RelativeTimeFormat(locale, { style: 'narrow', numeric: 'auto' });
  for (const [unit, ms] of UNITS) {
    if (elapsed >= ms) return formatter.format(-Math.floor(elapsed / ms), unit);
  }
  return formatter.format(0, 'second');
}

/** Why the person got the notice, as a message (spec 0030 §9). */
export function reasonMessage(n: Notice, inboxName: string | undefined, actorName: string | undefined): Message {
  switch (n.reason) {
    case 'assigned':
      return { key: 'notifications.row.assigned' };
    case 'new_message':
      return { key: 'notifications.row.newMessage', values: { count: n.count } };
    case 'new_conversation':
      return inboxName
        ? { key: 'notifications.row.newConversation', values: { inbox: inboxName } }
        : { key: 'notifications.row.newConversationNoInbox' };
    case 'mention':
      return actorName
        ? { key: 'notifications.row.mention', values: { name: actorName } }
        : { key: 'notifications.row.mentionSomeone' };
    case 'sla_missed':
      return { key: 'notifications.row.slaMissed' };
    case 'reminder':
      return { key: 'notifications.row.reminder' };
    case 'order_paid':
      return { key: 'notifications.row.orderPaid' };
  }
}
