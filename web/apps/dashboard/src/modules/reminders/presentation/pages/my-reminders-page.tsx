import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Link } from '@tanstack/react-router';
import { AlarmClockIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { contactDisplayName, useContact } from '@/modules/contacts';
import { formatDateTime } from '@/shared/i18n/format';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { LIST_STATUSES, type ListStatus, type ReminderItem } from '../../domain/reminder';
import { useMyReminders, useUpdateReminder } from '../hooks/queries';
import { errorKey } from '../view-models/messages';

loadLazyTexts();

function Contact({ id, number }: { id: string; number: number }) {
  const { t } = useTranslation();
  const c = useContact(id).data;
  return <>{t('reminders.page.conversation', { number, contact: c ? contactDisplayName(c) : '' })}</>;
}

/** «Mis recordatorios» (spec 0052 §9): pending, due and done, each one linking to its conversation. */
export function MyRemindersPage() {
  const { t, i18n } = useTranslation();
  useDocumentTitle('reminders.page.title');
  const [tab, setTab] = useState<ListStatus>('pending');
  const page = useMyReminders(tab);
  const update = useUpdateReminder();
  const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  const items: ReminderItem[] = page.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <PageContainer>
      <PageHeader title={t('reminders.page.title')} description={t('reminders.page.description')} />
      <div role="tablist" aria-label={t('reminders.page.title')} className="flex gap-1">
        {LIST_STATUSES.map((s) => (
          <Button
            key={s}
            role="tab"
            size="sm"
            aria-selected={tab === s}
            variant={tab === s ? 'secondary' : 'ghost'}
            onClick={() => setTab(s)}
          >
            {t(`reminders.page.tabs.${s}`)}
          </Button>
        ))}
      </div>
      <div role="tabpanel" className="flex flex-col gap-2">
        {page.isPending ? <Skeleton className="h-16" /> : null}
        {page.isError ? (
          <div className="flex items-center gap-2">
            <FormError message={t('reminders.page.error')} />
            <Button type="button" size="sm" variant="outline" onClick={() => void page.refetch()}>
              {t('reminders.page.retry')}
            </Button>
          </div>
        ) : null}
        {page.isSuccess && items.length === 0 ? (
          <p className="text-muted-foreground text-sm">{t(`reminders.page.empty.${tab}`)}</p>
        ) : null}
        <ul className="flex flex-col gap-2">
          {items.map(({ reminder: r, conversation: c }) => (
            <li key={r.id} className="flex items-start gap-3 rounded-lg border p-3" data-testid="my-reminder">
              <AlarmClockIcon className="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
              <div className="flex min-w-0 flex-1 flex-col gap-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-medium text-sm">{formatDateTime(r.dueAt, i18n.language, timeZone)}</span>
                  {r.status === 'due' ? <Badge variant="secondary">{t('reminders.status.due')}</Badge> : null}
                </div>
                {r.note ? <p className="whitespace-pre-wrap break-words text-sm">{r.note}</p> : null}
                <Link
                  to="/c/$conversationId"
                  params={{ conversationId: c.id }}
                  className="text-muted-foreground text-sm underline-offset-2 hover:underline"
                  aria-label={t('reminders.page.open')}
                >
                  <Contact id={c.contactId} number={c.number} />
                </Link>
              </div>
              {r.status === 'done' ? null : (
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={update.isPending}
                  onClick={() => update.mutate({ id: r.id, change: { status: 'done' } })}
                >
                  {t('reminders.panel.done')}
                </Button>
              )}
            </li>
          ))}
        </ul>
        {update.error ? <FormError message={t(errorKey(update.error))} /> : null}
        {page.hasNextPage ? (
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={page.isFetchingNextPage}
            onClick={() => void page.fetchNextPage()}
          >
            {t('reminders.page.loadMore')}
          </Button>
        ) : null}
      </div>
    </PageContainer>
  );
}
