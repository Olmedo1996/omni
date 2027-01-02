import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { Field, FieldLabel } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { SelectField } from '@omni/ui/components/select-field';
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@omni/ui/components/sheet';
import { Skeleton } from '@omni/ui/components/skeleton';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import type { TFunction } from 'i18next';
import { MinusIcon, PlusIcon, XIcon } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { formatDateTime } from '@/shared/i18n/format';

import {
  formatMoney,
  isClosed,
  isProviderMethod,
  LINK_PLACEHOLDER,
  type LineDraft,
  MAX_LINES,
  MAX_MESSAGE,
  MAX_QUANTITY,
  moneyInput,
  type Order,
  type OrderDraft,
  orderMessage,
  PAYMENT_METHODS,
  type PaymentMethod,
  type Product,
  parseMoney,
  providerCharges,
  validLink,
} from '../../domain/catalog';
import {
  useCancelOrder,
  useCatalogSettings,
  useMarkPaid,
  useOrder,
  useProducts,
  useRefetchOrder,
  useSaveOrder,
  useSendOrder,
} from '../hooks/queries';
import { isConflict, orderError } from '../view-models';

export interface OrderSheetProps {
  /** The order to open, or null with `open` for a new one. */
  orderId: string | null;
  open: boolean;
  conversationId: string;
  currency: string;
  /** conversations.write: may build and send orders. */
  canWrite: boolean;
  /** orders.manage: may mark paid and cancel anyone's. */
  canManage: boolean;
  me: string;
  onClose: () => void;
  /** A new order was saved: the sheet now shows it. */
  onCreated: (id: string) => void;
}

/** The side panel of an order (spec 0067 §9): its editor while open, its summary once closed. */
export function OrderSheet(props: OrderSheetProps) {
  const { t } = useTranslation();
  const order = useOrder(props.open ? props.orderId : null);
  const o = order.data;
  // Here and not in the editor: a save gives the order a new version, which starts the editor
  // over, and the message preview or the «saved» notice must outlive it.
  const [sending, setSending] = useState<Order | null>(null);
  const [saved, setSaved] = useState(false);
  useEffect(() => {
    if (!props.open) {
      setSending(null);
      setSaved(false);
    }
  }, [props.open]);
  return (
    <Sheet open={props.open} onOpenChange={(v) => (v ? null : props.onClose())}>
      <SheetContent side="right" closeLabel={t('catalog.editor.close')} className="w-full overflow-y-auto sm:max-w-xl">
        <SheetHeader>
          <SheetTitle className="flex items-center gap-2">
            {o ? t('catalog.editor.title', { number: o.number }) : t('catalog.editor.newTitle')}
            {o ? <StatusBadge order={o} /> : null}
          </SheetTitle>
          <SheetDescription>{t('catalog.editor.description')}</SheetDescription>
        </SheetHeader>
        {!props.open ? null : props.orderId && order.isPending ? (
          <Skeleton className="mx-4 h-40" />
        ) : props.orderId && order.isError ? (
          <div className="px-4">
            <FormError message={orderError(t, order.error)} />
          </div>
        ) : (
          <OrderBody
            key={`${o?.id ?? 'new'}-${o?.version ?? 0}`}
            {...props}
            order={o ?? null}
            saved={saved}
            setSaved={setSaved}
            onReview={setSending}
          />
        )}
        {sending ? <SendDialog order={sending} onClose={() => setSending(null)} /> : null}
      </SheetContent>
    </Sheet>
  );
}

export function StatusBadge({ order }: { order: Pick<Order, 'status'> }) {
  const { t } = useTranslation();
  const variant = order.status === 'paid' ? 'default' : order.status === 'cancelled' ? 'outline' : 'secondary';
  return <Badge variant={variant}>{t(`catalog.orders.status.${order.status}`)}</Badge>;
}

type EditorLine =
  | { kind: 'product'; productId: string; quantity: number }
  | { kind: 'shipping' | 'discount'; label: string; amount: string };

function OrderBody({
  order,
  conversationId,
  currency,
  canWrite,
  canManage,
  me,
  onCreated,
  saved,
  setSaved,
  onReview,
}: OrderSheetProps & {
  order: Order | null;
  saved: boolean;
  setSaved: (v: boolean) => void;
  onReview: (o: Order) => void;
}) {
  const { t, i18n } = useTranslation();
  const lang = i18n.language;
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  const cur = order?.currency ?? currency;
  const save = useSaveOrder();
  const cancel = useCancelOrder();
  const refetch = useRefetchOrder();
  const [lines, setLines] = useState<EditorLine[]>(() =>
    (order?.lines ?? []).map(
      (l): EditorLine =>
        l.kind === 'product'
          ? { kind: 'product', productId: l.productId ?? '', quantity: l.quantity }
          : { kind: l.kind, label: l.name, amount: moneyInput(Math.abs(l.amountMinor), cur, lang) },
    ),
  );
  const [method, setMethod] = useState<PaymentMethod>(order?.payment.method ?? 'none');
  // A provider shows when the company has it on, and on an order that already uses it.
  const providers = useCatalogSettings().data?.providers ?? [];
  // A connected provider that does not charge in the order's currency is left out, and named.
  const otherCurrency = providers.filter((p) => !providerCharges(p, cur));
  const methods = PAYMENT_METHODS.filter(
    (m) => !isProviderMethod(m) || (providers.includes(m) && providerCharges(m, cur)) || order?.payment.method === m,
  );
  const [url, setUrl] = useState(order?.payment.url ?? '');
  // The products the lines name: the order's copies, then what the search brought up.
  const [known, setKnown] = useState<Map<string, Product>>(() => {
    const m = new Map<string, Product>();
    for (const l of order?.lines ?? [])
      if (l.productId)
        m.set(l.productId, {
          id: l.productId,
          name: l.name,
          sku: l.sku,
          description: '',
          priceMinor: l.unitMinor,
          active: true,
          version: 0,
        });
    return m;
  });
  const [dirty, setDirty] = useState(order === null);
  const [problem, setProblem] = useState<string | null>(null);
  const [paying, setPaying] = useState(false);
  const editable = canWrite && (order === null || !isClosed(order.status));
  const mayCancel = order !== null && !isClosed(order.status) && (canManage || order.createdBy === me);

  const change = (next: EditorLine[]) => {
    setLines(next);
    setDirty(true);
    setSaved(false);
    setProblem(null);
  };

  const rows = lines.map((l) => {
    if (l.kind === 'product') {
      const p = known.get(l.productId);
      return { name: p?.name ?? '', amount: (p?.priceMinor ?? 0) * l.quantity, missing: !p?.active };
    }
    const v = parseMoney(l.amount, cur) ?? 0;
    return { name: l.label, amount: l.kind === 'discount' ? -v : v, missing: false };
  });
  const total = rows.reduce((n, r) => n + r.amount, 0);

  function draft(): OrderDraft | null {
    if (rows.some((r) => r.missing)) return fail(t('catalog.editor.missing'));
    if (lines.length === 0) return fail(t('catalog.editor.errors.empty_order'));
    const out: LineDraft[] = [];
    for (const l of lines) {
      if (l.kind === 'product') {
        out.push(l);
        continue;
      }
      if (l.label.trim() === '') return fail(t('catalog.editor.errors.label'));
      const v = parseMoney(l.amount, cur);
      if (!v) return fail(t('catalog.editor.errors.amount'));
      out.push({ kind: l.kind, label: l.label, amountMinor: v });
    }
    if (total <= 0) return fail(t('catalog.editor.errors.invalid_total'));
    if (method === 'link' && !validLink(url)) return fail(t('catalog.editor.errors.url'));
    return { lines: out, payment: { method, url: method === 'link' ? url.trim() : null } };
  }
  function fail(message: string): null {
    setProblem(message);
    return null;
  }

  function persist(then: (o: Order) => void) {
    const d = draft();
    if (!d) return;
    save.mutate(
      { conversationId, order, draft: d },
      {
        onSuccess: (o) => {
          setDirty(false);
          then(o);
          if (!order) onCreated(o.id);
        },
        onError: (e) => {
          setProblem(orderError(t, e));
          if (order && isConflict(e)) void refetch(order.id);
        },
      },
    );
  }

  function review() {
    if (order && !dirty) {
      onReview(order);
      return;
    }
    persist((o) => onReview(o));
  }

  return (
    <div className="flex flex-col gap-4 px-4 pb-6">
      {order?.status === 'sent' && editable ? (
        <p className="text-muted-foreground text-sm">{t('catalog.editor.sentNotice')}</p>
      ) : null}
      {order?.sentAt ? (
        <p className="text-muted-foreground text-xs">
          {t('catalog.editor.sentOn', { date: formatDateTime(order.sentAt, lang, zone) })}
        </p>
      ) : null}
      {order?.expiresAt && (order.status === 'sent' || order.status === 'expired') ? (
        <p className="text-muted-foreground text-xs">
          {t(order.status === 'expired' ? 'catalog.editor.expiredOn' : 'catalog.editor.expiresOn', {
            date: formatDateTime(order.expiresAt, lang, zone),
          })}
        </p>
      ) : null}
      {order?.paidAt ? (
        <p className="text-sm">
          {t('catalog.editor.paidOn', { date: formatDateTime(order.paidAt, lang, zone) })}
          {order.paidNote ? ` · ${t('catalog.editor.paidNote', { note: order.paidNote })}` : ''}
        </p>
      ) : null}

      {editable ? (
        <ProductSearch
          onPick={(p) => {
            setKnown((m) => new Map(m).set(p.id, p));
            const at = lines.findIndex((l) => l.kind === 'product' && l.productId === p.id);
            if (at >= 0) {
              const l = lines[at];
              if (l?.kind === 'product')
                change(
                  lines.map((x, i) => (i === at ? { ...l, quantity: Math.min(MAX_QUANTITY, l.quantity + 1) } : x)),
                );
            } else if (lines.length < MAX_LINES) change([...lines, { kind: 'product', productId: p.id, quantity: 1 }]);
          }}
          currency={cur}
        />
      ) : null}

      <ul className="flex flex-col gap-2" aria-label={t('catalog.orders.title')}>
        {lines.length === 0 ? <li className="text-muted-foreground text-sm">{t('catalog.editor.noLines')}</li> : null}
        {lines.map((l, i) => {
          const r = rows[i] ?? { name: '', amount: 0, missing: false };
          const key = l.kind === 'product' ? `p-${l.productId}` : `${l.kind}-${i}`;
          if (l.kind === 'product') {
            return (
              <li key={key} data-testid="order-line" className="flex flex-col gap-1 rounded-md border p-2">
                <div className="flex items-center gap-2">
                  <span className="min-w-0 flex-1 truncate text-sm font-medium">{r.name}</span>
                  {editable ? (
                    <span className="flex items-center gap-1">
                      <Button
                        type="button"
                        size="icon-sm"
                        variant="outline"
                        aria-label={t('catalog.editor.less', { name: r.name })}
                        onClick={() =>
                          change(
                            l.quantity <= 1
                              ? lines.filter((_, j) => j !== i)
                              : lines.map((x, j) => (j === i ? { ...l, quantity: l.quantity - 1 } : x)),
                          )
                        }
                      >
                        <MinusIcon aria-hidden="true" />
                      </Button>
                      <Input
                        aria-label={t('catalog.editor.quantity', { name: r.name })}
                        inputMode="numeric"
                        className="h-8 w-14 text-center tabular-nums"
                        value={String(l.quantity)}
                        onChange={(e) => {
                          const q = Number.parseInt(e.target.value, 10);
                          if (Number.isFinite(q) && q > 0)
                            change(lines.map((x, j) => (j === i ? { ...l, quantity: Math.min(MAX_QUANTITY, q) } : x)));
                        }}
                      />
                      <Button
                        type="button"
                        size="icon-sm"
                        variant="outline"
                        aria-label={t('catalog.editor.more', { name: r.name })}
                        onClick={() =>
                          change(
                            lines.map((x, j) =>
                              j === i ? { ...l, quantity: Math.min(MAX_QUANTITY, l.quantity + 1) } : x,
                            ),
                          )
                        }
                      >
                        <PlusIcon aria-hidden="true" />
                      </Button>
                    </span>
                  ) : (
                    <span className="text-muted-foreground text-sm tabular-nums">× {l.quantity}</span>
                  )}
                  <span className="w-28 text-right text-sm tabular-nums">{formatMoney(r.amount, cur, lang)}</span>
                </div>
                {r.missing ? <p className="text-destructive text-xs">{t('catalog.editor.missing')}</p> : null}
              </li>
            );
          }
          return (
            <li key={key} data-testid="order-line" className="flex items-end gap-2 rounded-md border p-2">
              {editable ? (
                <>
                  <div className="min-w-0 flex-1">
                    <TextField
                      id={`order-line-${i}-label`}
                      label={t(`catalog.orders.lines.${l.kind}`)}
                      value={l.label}
                      maxLength={120}
                      onChange={(e) => change(lines.map((x, j) => (j === i ? { ...l, label: e.target.value } : x)))}
                    />
                  </div>
                  <div className="w-32">
                    <TextField
                      id={`order-line-${i}-amount`}
                      label={t('catalog.editor.amount')}
                      inputMode="decimal"
                      value={l.amount}
                      onChange={(e) => change(lines.map((x, j) => (j === i ? { ...l, amount: e.target.value } : x)))}
                    />
                  </div>
                  <Button
                    type="button"
                    size="icon-sm"
                    variant="ghost"
                    aria-label={t('catalog.editor.remove', { name: l.label || t(`catalog.orders.lines.${l.kind}`) })}
                    onClick={() => change(lines.filter((_, j) => j !== i))}
                  >
                    <XIcon aria-hidden="true" />
                  </Button>
                </>
              ) : (
                <>
                  <span className="min-w-0 flex-1 truncate text-sm">{l.label}</span>
                  <span className="w-28 text-right text-sm tabular-nums">{formatMoney(r.amount, cur, lang)}</span>
                </>
              )}
            </li>
          );
        })}
      </ul>

      {editable ? (
        <div className="flex flex-wrap gap-2">
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={lines.length >= MAX_LINES}
            onClick={() =>
              change([...lines, { kind: 'shipping', label: t('catalog.orders.lines.shipping'), amount: '' }])
            }
          >
            {t('catalog.editor.addShipping')}
          </Button>
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={lines.length >= MAX_LINES}
            onClick={() =>
              change([...lines, { kind: 'discount', label: t('catalog.orders.lines.discount'), amount: '' }])
            }
          >
            {t('catalog.editor.addDiscount')}
          </Button>
        </div>
      ) : null}

      <div className="flex items-center justify-between border-t pt-3">
        <span className="font-medium">{t('catalog.editor.total')}</span>
        <span className="text-lg font-semibold tabular-nums" data-testid="order-total">
          {formatMoney(order && !dirty ? order.totalMinor : total, cur, lang)}
        </span>
      </div>

      {editable ? (
        <div className="grid gap-3 sm:grid-cols-2">
          <SelectField
            id="order-method"
            label={t('catalog.editor.payment')}
            value={method}
            onValueChange={(v) => {
              setMethod(PAYMENT_METHODS.find((m) => m === v) ?? 'none');
              setDirty(true);
              setSaved(false);
            }}
            options={methods.map((m) => ({ value: m, label: t(`catalog.editor.methods.${m}`) }))}
          />
          {method === 'link' ? (
            <TextField
              id="order-url"
              label={t('catalog.editor.url')}
              hint={t('catalog.editor.urlHint')}
              type="url"
              value={url}
              onChange={(e) => {
                setUrl(e.target.value);
                setDirty(true);
                setSaved(false);
              }}
            />
          ) : null}
          {isProviderMethod(method) ? (
            <p className="text-muted-foreground text-sm sm:col-span-2">
              {t('catalog.editor.providerHint', { name: t(`catalog.providers.names.${method}`) })}
            </p>
          ) : null}
          {method === 'pagopar' ? (
            <p className="text-muted-foreground text-sm sm:col-span-2">{t('catalog.editor.needsEmail')}</p>
          ) : null}
          {otherCurrency.length > 0 ? (
            <p className="text-muted-foreground text-sm sm:col-span-2">
              {t('catalog.editor.otherCurrency', {
                count: otherCurrency.length,
                names: otherCurrency.map((p) => t(`catalog.providers.names.${p}`)).join(', '),
                currency: cur,
              })}
            </p>
          ) : null}
        </div>
      ) : order?.payment.url ? (
        <p className="truncate text-sm">
          {t('catalog.editor.url')}: {order.payment.url}
        </p>
      ) : null}

      {problem ? <FormError message={problem} /> : null}
      {saved ? <FormStatus>{t('catalog.editor.saved')}</FormStatus> : null}
      {order && isClosed(order.status) ? (
        <p className="text-muted-foreground text-sm">{t('catalog.editor.closed')}</p>
      ) : null}

      <div className="flex flex-wrap gap-2">
        {editable ? (
          <>
            <Button type="button" onClick={review} disabled={save.isPending}>
              {order?.status === 'sent' || order?.status === 'expired'
                ? t('catalog.editor.resend')
                : t('catalog.editor.send')}
            </Button>
            <Button
              type="button"
              variant="outline"
              disabled={save.isPending || !dirty}
              onClick={() => persist(() => setSaved(true))}
            >
              {t('catalog.editor.saveDraft')}
            </Button>
          </>
        ) : null}
        {order && canManage && (order.status === 'sent' || order.status === 'expired') ? (
          <Button type="button" variant="outline" onClick={() => setPaying(true)}>
            {t('catalog.editor.markPaid')}
          </Button>
        ) : null}
        {order && mayCancel ? (
          <ConfirmDialog
            trigger={
              <Button type="button" variant="ghost" disabled={cancel.isPending}>
                {t('catalog.editor.cancelOrder')}
              </Button>
            }
            title={t('catalog.editor.cancelTitle', { number: order.number })}
            description={t('catalog.editor.cancelBody')}
            confirmLabel={t('catalog.editor.cancelOrder')}
            cancelLabel={t('catalog.editor.keep')}
            onConfirm={() => cancel.mutate(order, { onError: (e) => setProblem(orderError(t, e)) })}
          />
        ) : null}
      </div>

      {paying && order ? <PaidDialog order={order} onClose={() => setPaying(false)} /> : null}
    </div>
  );
}

/** The search of active products: a pick adds one, or one more. */
function ProductSearch({ onPick, currency }: { onPick: (p: Product) => void; currency: string }) {
  const { t, i18n } = useTranslation();
  const [q, setQ] = useState('');
  const products = useProducts(q, true);
  const list = useMemo(() => (products.data?.pages[0]?.items ?? []).slice(0, 8), [products.data]);
  return (
    <Field>
      <FieldLabel htmlFor="order-search">{t('catalog.editor.search')}</FieldLabel>
      <Input
        id="order-search"
        type="search"
        placeholder={t('catalog.editor.searchPlaceholder')}
        value={q}
        onChange={(e) => setQ(e.target.value)}
      />
      {products.isPending ? (
        <Skeleton className="h-8" />
      ) : list.length === 0 ? (
        <p className="text-muted-foreground text-sm">
          {q.trim() ? t('catalog.editor.noProducts') : t('catalog.editor.emptyCatalog')}
        </p>
      ) : (
        <ul className="flex flex-col">
          {list.map((p) => (
            <li key={p.id}>
              <button
                type="button"
                aria-label={t('catalog.editor.add', { name: p.name })}
                onClick={() => onPick(p)}
                className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50"
              >
                <PlusIcon aria-hidden="true" className="size-4 text-muted-foreground" />
                <span className="min-w-0 flex-1 truncate">{p.name}</span>
                {p.sku ? <span className="text-muted-foreground text-xs">{p.sku}</span> : null}
                <span className="tabular-nums">{formatMoney(p.priceMinor, currency, i18n.language)}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </Field>
  );
}

/** The message the customer gets, to read and change before it goes (spec 0067 §9). */
function SendDialog({ order, onClose }: { order: Order; onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const send = useSendOrder();
  const [text, setText] = useState(() =>
    orderMessage(
      order,
      {
        title: (number) => t('catalog.message.title', { number }),
        total: t('catalog.message.total'),
        pay: t('catalog.message.pay'),
      },
      i18n.language,
    ),
  );
  const tooLong = [...text].length > MAX_MESSAGE;
  // Through a provider the server creates the link and puts it where the text has {{link}}.
  const needsLink = isProviderMethod(order.payment.method);
  const noLink = needsLink && !text.includes(LINK_PLACEHOLDER);
  return (
    <Dialog open onOpenChange={(o) => (o ? null : onClose())}>
      <DialogContent closeLabel={t('catalog.send.cancel')}>
        <DialogTitle>{t('catalog.send.title', { number: order.number })}</DialogTitle>
        <DialogDescription>{t('catalog.send.description')}</DialogDescription>
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            if (!tooLong && !noLink && text.trim()) send.mutate({ order, text }, { onSuccess: onClose });
          }}
        >
          <Field>
            <FieldLabel htmlFor="order-message">{t('catalog.send.message')}</FieldLabel>
            <Textarea id="order-message" rows={8} value={text} onChange={(e) => setText(e.target.value)} />
          </Field>
          {needsLink ? (
            <p className="text-muted-foreground text-sm">
              {t('catalog.send.linkHint', { placeholder: LINK_PLACEHOLDER })}
            </p>
          ) : null}
          {noLink ? (
            <FormError message={t('catalog.editor.errors.no_link_placeholder', { placeholder: LINK_PLACEHOLDER })} />
          ) : null}
          {tooLong ? <FormError message={t('catalog.send.tooLong')} /> : null}
          {send.isError ? <FormError message={sendError(t, send.error)} /> : null}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={onClose}>
              {t('catalog.send.cancel')}
            </Button>
            <Button type="submit" disabled={send.isPending || tooLong || noLink || !text.trim()}>
              {t('catalog.send.confirm')}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function sendError(t: TFunction, e: unknown): string {
  const m = orderError(t, e);
  return m === t('catalog.editor.errors.generic') ? t('catalog.send.errors.generic') : m;
}

/** Marks a sent order paid by hand, with an optional note such as a receipt number. */
function PaidDialog({ order, onClose }: { order: Order; onClose: () => void }) {
  const { t } = useTranslation();
  const paid = useMarkPaid();
  const [note, setNote] = useState('');
  return (
    <Dialog open onOpenChange={(o) => (o ? null : onClose())}>
      <DialogContent closeLabel={t('catalog.paid.cancel')}>
        <DialogTitle>{t('catalog.paid.title', { number: order.number })}</DialogTitle>
        <DialogDescription>{t('catalog.paid.description')}</DialogDescription>
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            paid.mutate({ order, note }, { onSuccess: onClose });
          }}
        >
          <TextField
            id="order-paid-note"
            label={t('catalog.paid.note')}
            placeholder={t('catalog.paid.notePlaceholder')}
            value={note}
            maxLength={500}
            onChange={(e) => setNote(e.target.value)}
          />
          {paid.isError ? <FormError message={orderError(t, paid.error)} /> : null}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={onClose}>
              {t('catalog.paid.cancel')}
            </Button>
            <Button type="submit" disabled={paid.isPending}>
              {t('catalog.paid.confirm')}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
