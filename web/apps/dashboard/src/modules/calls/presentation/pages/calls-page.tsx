import { Button } from '@omni/ui/components/button';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { type Call, type CallFilter, formatDuration } from '../../domain/calls';
import { useCalls } from '../hooks/queries';

loadLazyTexts();

type Show = 'all' | 'missed' | 'answered';

const FILTERS: Record<Show, CallFilter> = {
  all: {},
  missed: { statuses: ['missed', 'rejected', 'no_answer'] },
  answered: { statuses: ['completed'] },
};

/** «Llamadas» (spec 0069 §9): the WhatsApp calls of the inboxes the person sees, newest first. */
export function CallsPage() {
  const { t, i18n } = useTranslation();
  useDocumentTitle('calls.list.title');
  const [show, setShow] = useState<Show>('all');
  const calls = useCalls(FILTERS[show]);
  const items = calls.data?.pages.flatMap((p) => p.items) ?? [];
  const when = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'short', timeStyle: 'short' });
  const showLabels: Record<Show, string> = {
    all: t('calls.list.all'),
    missed: t('calls.list.missedOnly'),
    answered: t('calls.list.answeredOnly'),
  };
  return (
    <PageContainer>
      <PageHeader title={t('calls.list.title')} description={t('calls.list.description')} />
      <fieldset className="flex flex-wrap items-center gap-2">
        <legend className="sr-only">{t('calls.list.filters')}</legend>
        {(Object.keys(FILTERS) as Show[]).map((s) => (
          <Button
            key={s}
            type="button"
            size="sm"
            variant={show === s ? 'default' : 'outline'}
            aria-pressed={show === s}
            onClick={() => setShow(s)}
          >
            {showLabels[s]}
          </Button>
        ))}
      </fieldset>
      {calls.isPending ? <Skeleton className="h-40 w-full" /> : null}
      {calls.isError ? (
        <p role="alert" className="text-sm">
          {t('calls.list.loadError')}
        </p>
      ) : null}
      {calls.isSuccess && items.length === 0 ? (
        <div className="flex flex-col gap-1 py-8 text-center">
          <p className="font-medium">{t('calls.list.empty')}</p>
          <p className="text-muted-foreground text-sm">{t('calls.list.emptyHint')}</p>
        </div>
      ) : null}
      {items.length > 0 ? (
        <table className="w-full text-sm">
          <thead className="text-left text-muted-foreground">
            <tr>
              <th className="py-2 font-medium">{t('calls.list.contact')}</th>
              <th className="py-2 font-medium">{t('calls.list.inbox')}</th>
              <th className="py-2 font-medium">{t('calls.list.state')}</th>
              <th className="py-2 font-medium">{t('calls.list.duration')}</th>
              <th className="py-2 font-medium">{t('calls.list.when')}</th>
            </tr>
          </thead>
          <tbody>
            {items.map((c) => (
              <Row key={c.id} call={c} when={when.format(c.ringingAt)} />
            ))}
          </tbody>
        </table>
      ) : null}
      {calls.hasNextPage ? (
        <div>
          <Button
            type="button"
            variant="outline"
            onClick={() => void calls.fetchNextPage()}
            disabled={calls.isFetchingNextPage}
          >
            {t('calls.list.more')}
          </Button>
        </div>
      ) : null}
    </PageContainer>
  );
}

function Row({ call, when }: { call: Call; when: string }) {
  const { t } = useTranslation();
  const state = t(`calls.statuses.${call.status}`);
  return (
    <tr className="border-t">
      <td className="py-2">
        <Link
          to="/c/$conversationId"
          params={{ conversationId: call.conversationId }}
          className="underline-offset-4 hover:underline"
        >
          {call.contactName || t('calls.list.conversation', { number: call.conversationNumber })}
        </Link>
      </td>
      <td className="py-2">{call.inboxName}</td>
      <td className="py-2">
        {state}
        {call.reason ? <span className="text-muted-foreground"> · {t(`calls.reasons.${call.reason}`)}</span> : null}
      </td>
      <td className="py-2 tabular-nums">
        {call.durationSeconds !== null ? formatDuration(call.durationSeconds) : '—'}
      </td>
      <td className="py-2">{when}</td>
    </tr>
  );
}
