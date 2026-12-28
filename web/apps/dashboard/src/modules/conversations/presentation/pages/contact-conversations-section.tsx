import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Tab, TabList } from '@omni/ui/components/tabs';
import { Link } from '@tanstack/react-router';
import { type ReactNode, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { ChannelIcon } from '../components/channel-icon';
import { useContactChannels, useContactConversationsOn } from '../hooks/queries';
import { ageText } from '../view-models/age';

loadLazyTexts();

const KNOWN = ['whatsapp', 'email', 'webchat', 'telegram', 'messenger', 'instagram', 'simulator'] as const;

/**
 * «Conversaciones» on a contact page (spec 0065): Todas and one tab per channel the contact wrote
 * from, with their counts, over the conversations the person can see. `frame` wraps it in the
 * page's own section.
 */
export function ContactConversationsSection({
  contactId,
  frame,
}: {
  contactId: string;
  frame: (title: string, count: number | null, body: ReactNode) => ReactNode;
}) {
  const { t, i18n } = useTranslation();
  const [channel, setChannel] = useState<string | null>(null);
  const channels = useContactChannels(contactId);
  const list = useContactConversationsOn(contactId, channel);
  const name = (c: string) =>
    (KNOWN as readonly string[]).includes(c)
      ? t(`conversations.contactChannels.channel.${c as (typeof KNOWN)[number]}`)
      : t('conversations.contactChannels.channel.other');
  const total = (channels.data ?? []).reduce((n, c) => n + c.count, 0);

  const body = (
    <div className="flex flex-col gap-3">
      {channels.data && channels.data.length > 1 ? (
        <TabList label={t('conversations.contactChannels.tabs')}>
          <Tab selected={channel === null} onSelect={() => setChannel(null)}>
            {t('conversations.contactChannels.tab', { channel: t('conversations.contactChannels.all'), count: total })}
          </Tab>
          {channels.data.map((c) => (
            <Tab key={c.channel} selected={channel === c.channel} onSelect={() => setChannel(c.channel)}>
              <span className="inline-flex items-center gap-1.5">
                <ChannelIcon provider={c.channel} label={name(c.channel)} />
                {t('conversations.contactChannels.tab', { channel: name(c.channel), count: c.count })}
              </span>
            </Tab>
          ))}
        </TabList>
      ) : null}
      {list.isPending ? (
        <div className="flex flex-col gap-2" aria-busy="true">
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
        </div>
      ) : list.isError ? (
        <div className="flex flex-col items-start gap-2">
          <p className="text-muted-foreground">{t('conversations.contactChannels.error')}</p>
          <Button type="button" size="sm" variant="outline" onClick={() => void list.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : list.data.length === 0 ? (
        <p className="text-muted-foreground">{t('conversations.contactChannels.none')}</p>
      ) : (
        <ul className="-mx-2 flex flex-col">
          {list.data.map((x) => (
            <li key={x.id}>
              <Link
                to="/c/$conversationId"
                params={{ conversationId: x.id }}
                className="flex flex-col gap-0.5 rounded-md px-2 py-1.5 hover:bg-muted"
              >
                <span className="flex items-center gap-2 text-sm">
                  <span className="font-medium tabular-nums">#{x.number}</span>
                  <Badge variant={x.status === 'resolved' ? 'outline' : 'secondary'}>
                    {t(`conversations.status.${x.status}`)}
                  </Badge>
                  <time dateTime={x.lastActivityAt.toISOString()} className="ml-auto text-muted-foreground text-xs">
                    {ageText(x.lastActivityAt, new Date(), i18n.language)}
                  </time>
                </span>
                <span className="truncate text-muted-foreground text-xs">
                  {x.subject || x.lastMessagePreview || t('conversations.row.noMessages')}
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
  return <>{frame(t('conversations.contactChannels.title'), channels.data ? total : null, body)}</>;
}
