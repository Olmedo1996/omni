import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { Skeleton } from '@omni/ui/components/skeleton';
import { PlusIcon } from 'lucide-react';
import { type ReactNode, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { hasPermission, useActiveTenant } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { type Deal, sortDeals } from '../../domain/deal';
import { useDealsOf, usePipelines } from '../hooks/queries';
import { money } from '../view-models/labels';
import { DealFormDialog } from './deal-form-dialog';
import { DealSheet } from './deal-sheet';

loadLazyTexts();

/**
 * «Oportunidades» on a contact page or in a conversation's panel (spec 0060 §4): its deals, open
 * first, each opening its side panel, and «Nueva oportunidad» for that contact (and linked to
 * the conversation, from one). `frame` wraps it in the place's own section.
 */
export function DealsSection({
  contactId,
  contactName,
  conversationId,
  frame,
}: {
  contactId: string;
  contactName: string;
  conversationId?: string;
  frame: (title: string, count: number | null, body: ReactNode) => ReactNode;
}) {
  const { t, i18n } = useTranslation();
  const tenant = useActiveTenant().data;
  const canRead = tenant?.permissions ? hasPermission(tenant, 'deals.read') : true;
  const canWrite = tenant?.permissions ? hasPermission(tenant, 'deals.write') : true;
  const deals = useDealsOf(conversationId ? { conversationId } : { contactId });
  const pipelines = usePipelines(true);
  const [creating, setCreating] = useState(false);
  const [openId, setOpenId] = useState<string | null>(null);
  if (!canRead) return null;
  const list = pipelines.data ?? [];
  const active = list.filter((p) => !p.archived);
  const where = (d: Deal) => {
    const p = list.find((x) => x.id === d.pipelineId);
    return {
      stage: p?.stages.find((s) => s.id === d.stageId)?.name ?? '',
      amount: money(d.amountCents, p?.currency ?? 'USD', i18n.language),
    };
  };
  const items = sortDeals(deals.data ?? []);

  const body = (
    <div className="flex flex-col gap-2">
      {deals.isPending ? (
        <Skeleton className="h-10 w-full" />
      ) : deals.isError ? (
        <div className="flex flex-col items-start gap-2">
          <p className="text-muted-foreground text-sm">{t('deals.section.error')}</p>
          <Button type="button" size="sm" variant="outline" onClick={() => void deals.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : items.length === 0 ? (
        <p className="text-muted-foreground text-sm">{t('deals.section.none')}</p>
      ) : (
        <ul className="-mx-2 flex flex-col">
          {items.map((d) => (
            <li key={d.id}>
              <button
                type="button"
                data-testid="deal-row"
                onClick={() => setOpenId(d.id)}
                className="flex w-full flex-col gap-0.5 rounded-md px-2 py-1.5 text-left text-sm outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50"
              >
                <span className="flex items-center gap-2">
                  <span className="truncate font-medium">{d.title}</span>
                  {d.status !== 'open' ? (
                    <Badge variant={d.status === 'won' ? 'default' : 'destructive'}>
                      {t(`deals.sheet.status.${d.status}`)}
                    </Badge>
                  ) : null}
                </span>
                <span className="text-muted-foreground text-xs tabular-nums">{t('deals.section.line', where(d))}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
      {canWrite && active.length > 0 ? (
        <Button type="button" size="sm" variant="outline" className="self-start" onClick={() => setCreating(true)}>
          <PlusIcon aria-hidden="true" />
          {t('deals.section.new')}
        </Button>
      ) : null}
      {creating ? (
        <DealFormDialog
          open={creating}
          onOpenChange={setCreating}
          pipelines={active}
          contact={{ id: contactId, name: contactName }}
          conversationId={conversationId}
        />
      ) : null}
      <DealSheet dealId={openId} pipelines={list} canWrite={canWrite} onClose={() => setOpenId(null)} />
    </div>
  );
  return frame(t('deals.section.title'), deals.data ? items.length : null, body);
}
