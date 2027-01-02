import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { Order, OrderDraft, PaymentProvider, Product, ProductFields, ProviderInput } from '../../domain/catalog';

/** Every query of the catalog and the orders hangs from here. */
export const CATALOG_KEY = ['catalog'] as const;
const ORDERS = [...CATALOG_KEY, 'orders'] as const;

export function useCatalogSettings() {
  const c = useContainer();
  return useQuery({ queryKey: [...CATALOG_KEY, 'settings'], queryFn: () => c.catalog.settings(), staleTime: 60_000 });
}

export function useSaveCurrency() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ currency, version }: { currency: string; version: number }) =>
      c.catalog.saveSettings(currency, version),
    onSuccess: (s) => qc.setQueryData([...CATALOG_KEY, 'settings'], s),
  });
}

/** Saves how many hours a provider's link takes payments (spec 0078). */
export function useSaveLinkHours() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ currency, version, hours }: { currency: string; version: number; hours: number }) =>
      c.catalog.saveSettings(currency, version, hours),
    onSuccess: (s) => qc.setQueryData([...CATALOG_KEY, 'settings'], s),
  });
}

/** Mercado Pago and Stripe as the settings show them (catalog.manage). */
export function usePaymentProviders(enabled: boolean) {
  const c = useContainer();
  return useQuery({ queryKey: [...CATALOG_KEY, 'providers'], queryFn: () => c.catalog.paymentProviders(), enabled });
}

/** A provider changed: its card and the methods the orders offer. */
function useRefreshProviders() {
  const qc = useQueryClient();
  return () =>
    Promise.all([
      qc.invalidateQueries({ queryKey: [...CATALOG_KEY, 'providers'] }),
      qc.invalidateQueries({ queryKey: [...CATALOG_KEY, 'settings'] }),
    ]);
}

export function useSavePaymentProvider() {
  const c = useContainer();
  const refresh = useRefreshProviders();
  return useMutation({
    mutationFn: ({ provider, input, version }: { provider: PaymentProvider; input: ProviderInput; version: number }) =>
      c.catalog.savePaymentProvider(provider, input, version),
    onSuccess: refresh,
  });
}

export function useDeletePaymentProvider() {
  const c = useContainer();
  const refresh = useRefreshProviders();
  return useMutation({
    mutationFn: ({ provider, version }: { provider: PaymentProvider; version: number }) =>
      c.catalog.deletePaymentProvider(provider, version),
    onSuccess: refresh,
  });
}

/** A page of products after another, for the settings table and the editor's search. */
export function useProducts(q: string, active: boolean | null, enabled = true) {
  const c = useContainer();
  return useInfiniteQuery({
    queryKey: [...CATALOG_KEY, 'products', q.trim(), active],
    queryFn: ({ pageParam }) => c.catalog.products(q, active, pageParam),
    initialPageParam: '',
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    enabled,
  });
}

function useRefreshProducts() {
  const qc = useQueryClient();
  return () => qc.invalidateQueries({ queryKey: [...CATALOG_KEY, 'products'] });
}

export function useSaveProduct() {
  const c = useContainer();
  const refresh = useRefreshProducts();
  return useMutation({
    mutationFn: ({ product, fields }: { product: Product | null; fields: ProductFields }) =>
      product ? c.catalog.updateProduct(product.id, fields, product.version) : c.catalog.createProduct(fields),
    onSuccess: refresh,
  });
}

export function useDeleteProduct() {
  const c = useContainer();
  const refresh = useRefreshProducts();
  return useMutation({ mutationFn: (p: Product) => c.catalog.deleteProduct(p.id), onSuccess: refresh });
}

/** The orders of a conversation (its panel) or of a contact (its page). */
export function useOrdersOf(of: { conversationId: string } | { contactId: string }) {
  const c = useContainer();
  const key = 'contactId' in of ? ['contact', of.contactId] : ['conversation', of.conversationId];
  return useQuery({
    queryKey: [...ORDERS, ...key],
    queryFn: () =>
      'contactId' in of ? c.catalog.contactOrders(of.contactId) : c.catalog.conversationOrders(of.conversationId),
  });
}

export function useOrder(id: string | null) {
  const c = useContainer();
  return useQuery({
    queryKey: [...ORDERS, 'detail', id],
    queryFn: () => c.catalog.order(id ?? ''),
    enabled: id !== null,
    retry: false,
  });
}

/** Every order change: the order shows the server's copy and the lists refetch. */
function useOrderMutation<V>(fn: (v: V) => Promise<Order>) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (o) => {
      qc.setQueryData([...ORDERS, 'detail', o.id], o);
      void qc.invalidateQueries({ queryKey: ORDERS, predicate: (q) => q.queryKey[2] !== 'detail' });
    },
  });
}

export function useSaveOrder() {
  const c = useContainer();
  return useOrderMutation(
    ({ conversationId, order, draft }: { conversationId: string; order: Order | null; draft: OrderDraft }) =>
      order ? c.catalog.updateOrder(order.id, draft, order.version) : c.catalog.createOrder(conversationId, draft),
  );
}

export function useSendOrder() {
  const c = useContainer();
  return useOrderMutation(({ order, text }: { order: Order; text: string }) =>
    c.catalog.sendOrder(order.id, text, order.version),
  );
}

export function useMarkPaid() {
  const c = useContainer();
  return useOrderMutation(({ order, note }: { order: Order; note: string }) => c.catalog.markPaid(order.id, note));
}

export function useCancelOrder() {
  const c = useContainer();
  return useOrderMutation((order: Order) => c.catalog.cancelOrder(order.id));
}

/** After a conflict the order is read again. */
export function useRefetchOrder() {
  const qc = useQueryClient();
  return (id: string) => qc.invalidateQueries({ queryKey: [...ORDERS, 'detail', id] });
}
