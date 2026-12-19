import { Button } from '@omni/ui/components/button';
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@omni/ui/components/sheet';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Link, useNavigate } from '@tanstack/react-router';
import { SettingsIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { contactDisplayName, useContact } from '@/modules/contacts';
import { useInbox } from '@/modules/inboxes';
import { useCompanyMembers } from '@/modules/tenancy';
import { useTranslateMessage } from '@/shared/i18n/message';

import type { Notice } from '../../domain/notification';
import { NoticeRow } from '../components/notice-row';
import { useNoticeCommands, useNotices } from '../hooks/queries';
import { ageText, reasonMessage } from '../view-models/notice';

type Tab = 'unread' | 'all';

function Row({ notice, onOpen }: { notice: Notice; onOpen: (n: Notice) => void }) {
  const { t, i18n } = useTranslation();
  const translate = useTranslateMessage();
  const contact = useContact(notice.contactId).data;
  const inbox = useInbox(notice.inboxId).data;
  const members = useCompanyMembers().data;
  const actor = notice.actor.id ? members?.find((m) => m.userId === notice.actor.id)?.displayName : undefined;
  const { read, unread } = useNoticeCommands();
  const contactName = contact ? contactDisplayName(contact) : '…';
  return (
    <NoticeRow
      notice={notice}
      title={t('notifications.row.title', { number: notice.conversationNumber, contact: contactName })}
      reason={translate(reasonMessage(notice, inbox?.name, actor)) ?? ''}
      inbox={inbox?.name ?? ''}
      age={ageText(notice.lastActivityAt, new Date(), i18n.language)}
      onOpen={() => onOpen(notice)}
      onToggleRead={() => (notice.read ? unread.mutate(notice.id) : read.mutate(notice.id))}
    />
  );
}

function List({ tab, onOpen }: { tab: Tab; onOpen: (n: Notice) => void }) {
  const { t } = useTranslation();
  const q = useNotices(tab);
  if (q.isPending) {
    return (
      <div className="flex flex-col gap-2 p-4" aria-busy="true">
        <span className="sr-only">{t('common.loading')}</span>
        <Skeleton className="h-12" />
        <Skeleton className="h-12" />
        <Skeleton className="h-12" />
      </div>
    );
  }
  if (q.isError) {
    return (
      <div role="alert" className="flex flex-col items-start gap-2 p-4">
        <p>{t('notifications.center.error')}</p>
        <Button variant="outline" size="sm" onClick={() => void q.refetch()}>
          {t('notifications.center.retry')}
        </Button>
      </div>
    );
  }
  const items = q.data.pages.flatMap((p) => p.items);
  if (items.length === 0) {
    return (
      <p className="p-4 text-muted-foreground">
        {tab === 'unread' ? t('notifications.center.emptyUnread') : t('notifications.center.empty')}
      </p>
    );
  }
  return (
    <>
      <ul aria-label={t('notifications.center.title')}>
        {items.map((n) => (
          <Row key={n.id} notice={n} onOpen={onOpen} />
        ))}
      </ul>
      {q.hasNextPage ? (
        <div className="p-3">
          <Button variant="ghost" size="sm" disabled={q.isFetchingNextPage} onClick={() => void q.fetchNextPage()}>
            {t('notifications.center.loadMore')}
          </Button>
        </div>
      ) : null}
    </>
  );
}

/** The center that opens from the bell (spec 0030 §9): unread and all, mark read, open. */
export function NotificationCenter({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const { t } = useTranslation();
  const [tab, setTab] = useState<Tab>('unread');
  const navigate = useNavigate();
  const { read, readAll } = useNoticeCommands();
  const openNotice = (n: Notice) => {
    if (!n.read) read.mutate(n.id);
    onOpenChange(false);
    void navigate({ to: '/c/$conversationId', params: { conversationId: n.conversationId } });
  };
  const tabs: { id: Tab; label: string }[] = [
    { id: 'unread', label: t('notifications.center.unread') },
    { id: 'all', label: t('notifications.center.all') },
  ];
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent side="right" closeLabel={t('notifications.center.close')} className="gap-0 p-0 sm:max-w-md">
        <SheetHeader className="border-b pr-12">
          <SheetTitle>{t('notifications.center.title')}</SheetTitle>
          <SheetDescription>{t('notifications.center.description')}</SheetDescription>
        </SheetHeader>
        <div className="flex items-center gap-1 border-b px-2 py-1.5">
          <div role="tablist" aria-label={t('notifications.center.title')} className="flex gap-1">
            {tabs.map(({ id, label }) => (
              <Button
                key={id}
                role="tab"
                aria-selected={tab === id}
                variant={tab === id ? 'secondary' : 'ghost'}
                size="sm"
                onClick={() => setTab(id)}
              >
                {label}
              </Button>
            ))}
          </div>
          <Button
            variant="ghost"
            size="sm"
            className="ml-auto"
            disabled={readAll.isPending}
            onClick={() => readAll.mutate()}
          >
            {t('notifications.center.markAll')}
          </Button>
          <Button variant="ghost" size="icon-sm" asChild>
            <Link
              to="/settings/notifications"
              aria-label={t('notifications.center.settings')}
              onClick={() => onOpenChange(false)}
            >
              <SettingsIcon aria-hidden="true" />
            </Link>
          </Button>
        </div>
        <div role="tabpanel" className="min-h-0 flex-1 overflow-y-auto">
          <List tab={tab} onOpen={openNotice} />
        </div>
      </SheetContent>
    </Sheet>
  );
}
