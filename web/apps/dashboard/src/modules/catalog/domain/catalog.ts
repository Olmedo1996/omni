// The company's catalog and the orders of a conversation (spec 0067). Pure: no I/O.

export interface CatalogSettings {
  /** ISO 4217 code, ARS until an admin picks another. */
  currency: string;
  /** Spec 0078: how many hours a provider's link takes payments before the order expires. */
  linkHours: number;
  version: number;
  /** The payment providers connected and turned on, which orders can be paid through. */
  providers: PaymentProvider[];
}

/**
 * A payment service the company connects with its own account: Mercado Pago and Stripe (spec 0067
 * part 2), Bancard, Pagopar and dLocal Go, the ones of companies in Paraguay (spec 0068).
 */
export type PaymentProvider = 'mercadopago' | 'stripe' | 'bancard' | 'pagopar' | 'dlocalgo';
export const PAYMENT_PROVIDERS: readonly PaymentProvider[] = [
  'mercadopago',
  'stripe',
  'bancard',
  'pagopar',
  'dlocalgo',
];

/** Providers with their own address for test keys. */
export const hasTestMode = (p: PaymentProvider): boolean => p === 'bancard' || p === 'dlocalgo';

/** The currencies dLocal Go charges in (one per country). */
const DLOCAL_CURRENCIES = ['PYG', 'ARS', 'BOB', 'BRL', 'CLP', 'COP', 'MXN', 'PEN', 'UYU', 'CRC', 'GTQ', 'DOP'];

/** Whether a provider charges in a currency: Bancard and Pagopar only in guaraníes. */
export function providerCharges(p: PaymentProvider, currency: string): boolean {
  const c = currency.toUpperCase();
  if (p === 'bancard' || p === 'pagopar') return c === 'PYG';
  if (p === 'dlocalgo') return DLOCAL_CURRENCIES.includes(c);
  return true;
}

/** A provider as the settings show it: never its keys. */
export interface ProviderSettings {
  provider: PaymentProvider;
  connected: boolean;
  enabled: boolean;
  /** The keys are of the provider's test environment (Bancard, dLocal Go). */
  testMode: boolean;
  /** The last characters of the key, «…1234». */
  hint: string | null;
  /** Where the provider sends its notices; Stripe needs it pasted in its dashboard. */
  webhookUrl: string | null;
  version: number;
}

/** What an admin saves: empty keys keep the saved ones. */
export interface ProviderInput {
  enabled: boolean;
  testMode: boolean;
  secret: string;
  webhookSecret: string;
}

export interface Product {
  id: string;
  name: string;
  sku: string | null;
  description: string;
  /** In minor units of the company's currency (cents). */
  priceMinor: number;
  active: boolean;
  version: number;
}

export interface ProductFields {
  name: string;
  sku: string;
  description: string;
  priceMinor: number;
  active: boolean;
}

export interface ProductPage {
  items: Product[];
  nextCursor: string | null;
}

export type LineKind = 'product' | 'shipping' | 'discount';
export const LINE_KINDS: readonly LineKind[] = ['product', 'shipping', 'discount'];

export type OrderStatus = 'draft' | 'sent' | 'paid' | 'cancelled' | 'expired';
export const ORDER_STATUSES: readonly OrderStatus[] = ['draft', 'sent', 'paid', 'cancelled', 'expired'];

export type PaymentMethod = 'none' | 'link' | PaymentProvider;
export const PAYMENT_METHODS: readonly PaymentMethod[] = ['none', 'link', ...PAYMENT_PROVIDERS];

/** Whether omni creates the link of the method in a provider's account when it sends the order. */
export const isProviderMethod = (m: PaymentMethod): m is PaymentProvider =>
  (PAYMENT_PROVIDERS as readonly string[]).includes(m);

/** Where the text of an order paid through a provider takes the link that omni creates. */
export const LINK_PLACEHOLDER = '{{link}}';

export interface Payment {
  method: PaymentMethod;
  url: string | null;
}

/** A line as the order keeps it: a copy of the product's name and price when it was added. */
export interface OrderLine {
  kind: LineKind;
  productId: string | null;
  name: string;
  sku: string | null;
  unitMinor: number;
  quantity: number;
  /** Negative for a discount. */
  amountMinor: number;
}

export interface Order {
  id: string;
  conversationId: string;
  contactId: string;
  number: number;
  status: OrderStatus;
  currency: string;
  totalMinor: number;
  payment: Payment;
  messageId: string | null;
  sentAt: Date | null;
  /** Spec 0078: when a sent order paid through a provider expires unpaid. */
  expiresAt: Date | null;
  paidAt: Date | null;
  paidNote: string | null;
  createdBy: string | null;
  lines: OrderLine[];
  version: number;
  createdAt: Date;
}

/** A line of the editor: a product with its quantity, or a shipping or discount amount. */
export type LineDraft =
  | { kind: 'product'; productId: string; quantity: number }
  | { kind: 'shipping' | 'discount'; label: string; amountMinor: number };

export interface OrderDraft {
  lines: LineDraft[];
  payment: Payment;
}

export const MAX_LINES = 50;
export const MAX_QUANTITY = 9999;
export const MAX_MESSAGE = 4000;

/** Whether an order can still change: a paid or cancelled one is closed. */
export const isClosed = (s: OrderStatus) => s === 'paid' || s === 'cancelled';

/** The digits after the decimal point of a currency (2 for ARS and USD, 0 for JPY). */
export function currencyDigits(currency: string): number {
  try {
    return new Intl.NumberFormat('en', { style: 'currency', currency }).resolvedOptions().maximumFractionDigits ?? 2;
  } catch {
    return 2;
  }
}

/** An amount in minor units as the person reads it: «$ 21.500,00». */
export function formatMoney(minor: number, currency: string, locale: string): string {
  const digits = currencyDigits(currency);
  const value = minor / 10 ** digits;
  try {
    return new Intl.NumberFormat(locale, { style: 'currency', currency, minimumFractionDigits: digits }).format(value);
  } catch {
    return `${currency} ${value.toFixed(digits)}`;
  }
}

/**
 * What the person typed as an amount, in minor units, or null when it is not one. Accepts
 * «1500», «1.500,50» and «1,500.50»: the last separator followed by up to the currency's
 * digits is the decimal one.
 */
export function parseMoney(text: string, currency: string): number | null {
  const s = text.trim().replace(/\s/g, '');
  if (!/^\d[\d.,]*$/.test(s)) return null;
  const digits = currencyDigits(currency);
  const last = Math.max(s.lastIndexOf(','), s.lastIndexOf('.'));
  let whole = s;
  let fraction = '';
  if (last >= 0) {
    const tail = s.slice(last + 1);
    // «1.500» is fifteen hundred; «1,5» and «1.500,50» have a decimal part.
    if (digits > 0 && tail.length <= digits) {
      whole = s.slice(0, last);
      fraction = tail;
    }
  }
  whole = whole.replace(/[.,]/g, '');
  if (whole === '' && fraction === '') return null;
  const minor = Number(whole || '0') * 10 ** digits + Number(fraction.padEnd(digits, '0') || '0');
  return Number.isSafeInteger(minor) ? minor : null;
}

/** An amount in minor units as a value for an input: «1500,50» in Spanish, «1500.50» in English. */
export function moneyInput(minor: number, currency: string, locale: string): string {
  const digits = currencyDigits(currency);
  if (digits === 0) return String(minor);
  const sep = (1.5).toLocaleString(locale).includes(',') ? ',' : '.';
  const s = String(Math.abs(minor)).padStart(digits + 1, '0');
  return `${minor < 0 ? '-' : ''}${s.slice(0, -digits)}${sep}${s.slice(-digits)}`;
}

/** Whether a payment link is one the server takes: https with a host. */
export function validLink(url: string): boolean {
  try {
    const u = new URL(url.trim());
    return u.protocol === 'https:' && u.hostname !== '' && u.username === '' && u.password === '';
  } catch {
    return false;
  }
}

export interface MessageWords {
  /** «Pedido #{{number}}». */
  title: (number: number) => string;
  total: string;
  pay: string;
}

/**
 * The text the customer gets (spec 0067 §4, step 4): a line per product, shipping and discount,
 * the total and the link. The person sees it, may change it, and sends it.
 */
export function orderMessage(
  o: Pick<Order, 'number' | 'currency' | 'totalMinor' | 'lines' | 'payment'>,
  w: MessageWords,
  locale: string,
): string {
  const m = (n: number) => formatMoney(n, o.currency, locale);
  const lines = o.lines.map((l) =>
    l.kind === 'product' ? `${l.quantity} × ${l.name}: ${m(l.amountMinor)}` : `${l.name}: ${m(l.amountMinor)}`,
  );
  const out = [w.title(o.number), ...lines, `${w.total}: ${m(o.totalMinor)}`];
  if (o.payment.method === 'link' && o.payment.url) out.push(`${w.pay}: ${o.payment.url}`);
  // A provider's link exists only once the order is sent: the server puts it in its place.
  if (isProviderMethod(o.payment.method)) out.push(`${w.pay}: ${LINK_PLACEHOLDER}`);
  return out.join('\n');
}

/** Orders as a list shows them: open ones first, then the newest. */
export function sortOrders(list: readonly Order[]): Order[] {
  const rank = (s: OrderStatus) => (s === 'draft' || s === 'sent' || s === 'expired' ? 0 : 1);
  return [...list].sort((a, b) => rank(a.status) - rank(b.status) || b.number - a.number);
}

/** The currencies the settings offer first; the server takes any ISO 4217 code. */
export const CURRENCIES = ['ARS', 'USD', 'EUR', 'PYG', 'BRL', 'CLP', 'COP', 'MXN', 'PEN', 'UYU'] as const;

/** The hours a company may give a payment link (spec 0078). */
export const LINK_HOURS = { min: 1, max: 720, default: 72 } as const;

/** Whether h is a number of hours the backend accepts for a link. */
export const validLinkHours = (h: number) => Number.isInteger(h) && h >= LINK_HOURS.min && h <= LINK_HOURS.max;
