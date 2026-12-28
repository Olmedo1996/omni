import { Button } from '@omni/ui/components/button';
import { Skeleton } from '@omni/ui/components/skeleton';
import { PlusIcon } from 'lucide-react';
import { type ReactNode, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useCurrentUser } from '@/modules/identity';
import { hasPermission, useActiveTenant } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { formatMoney, sortOrders } from '../../domain/catalog';
import { useCatalogSettings, useOrdersOf } from '../hooks/queries';
import { OrderSheet, StatusBadge } from './order-sheet';

loadLazyTexts();

/**
 * «Pedidos» in a conversation's panel or on a contact page (spec 0067 §9): its orders, open ones
 * first, each opening its side panel, and, in a conversation, «Nuevo pedido» (also Alt+P).
 * `frame` wraps it in the place's own section.
 */
export function OrdersSection({
  contactId,
  conversationId,
  frame,
}: {
  contactId?: string;
  conversationId?: string;
  frame: (title: string, count: number | null, body: ReactNode) => ReactNode;
}) {
  const { t, i18n } = useTranslation();
  const tenant = useActiveTenant().data;
  const me = useCurrentUser().data?.id ?? '';
  const canWrite = tenant?.permissions ? hasPermission(tenant, 'conversations.write') : true;
  const canManage = hasPermission(tenant, 'orders.manage');
  const orders = useOrdersOf(conversationId ? { conversationId } : { contactId: contactId ?? '' });
  const settings = useCatalogSettings();
  const [open, setOpen] = useState<{ id: string | null; conversationId: string } | null>(null);
  const canCreate = canWrite && conversationId !== undefined;

  // Alt+P opens a new order in the open conversation (spec 0067 §9).
  useEffect(() => {
    if (!canCreate || !conversationId) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.altKey && !e.ctrlKey && !e.metaKey && e.code === 'KeyP') {
        e.preventDefault();
        setOpen({ id: null, conversationId });
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [canCreate, conversationId]);

  const items = sortOrders(orders.data ?? []);
  const body = (
    <div className="flex flex-col gap-2">
      {orders.isPending ? (
        <Skeleton className="h-10 w-full" />
      ) : orders.isError ? (
        <div className="flex flex-col items-start gap-2">
          <p className="text-muted-foreground text-sm">{t('catalog.orders.error')}</p>
          <Button type="button" size="sm" variant="outline" onClick={() => void orders.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : items.length === 0 ? (
        <p className="text-muted-foreground text-sm">{t('catalog.orders.none')}</p>
      ) : (
        <ul className="-mx-2 flex flex-col">
          {items.map((o) => (
            <li key={o.id}>
              <button
                type="button"
                data-testid="order-row"
                onClick={() => setOpen({ id: o.id, conversationId: o.conversationId })}
                className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50"
              >
                <span className="font-medium">{t('catalog.orders.number', { number: o.number })}</span>
                <span className="flex-1 text-right tabular-nums text-muted-foreground">
                  {formatMoney(o.totalMinor, o.currency, i18n.language)}
                </span>
                <StatusBadge order={o} />
              </button>
            </li>
          ))}
        </ul>
      )}
      {canCreate && conversationId ? (
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="self-start"
          aria-keyshortcuts="Alt+P"
          title={t('catalog.orders.shortcut')}
          onClick={() => setOpen({ id: null, conversationId })}
        >
          <PlusIcon aria-hidden="true" />
          {t('catalog.orders.new')}
        </Button>
      ) : null}
      <OrderSheet
        open={open !== null}
        orderId={open?.id ?? null}
        conversationId={open?.conversationId ?? conversationId ?? ''}
        currency={settings.data?.currency ?? 'ARS'}
        canWrite={canWrite}
        canManage={canManage}
        me={me}
        onClose={() => setOpen(null)}
        onCreated={(id) => setOpen((o) => (o ? { ...o, id } : o))}
      />
    </div>
  );
  return frame(t('catalog.orders.title'), orders.data ? items.length : null, body);
}
