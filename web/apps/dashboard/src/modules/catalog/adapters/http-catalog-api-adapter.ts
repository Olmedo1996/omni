import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import {
  type CatalogSettings,
  LINE_KINDS,
  type LineDraft,
  ORDER_STATUSES,
  type Order,
  type OrderDraft,
  type OrderLine,
  type Product,
  type ProductFields,
  type ProductPage,
} from '../domain/catalog';
import {
  CatalogForbiddenError,
  CatalogNotFoundError,
  CatalogProblemError,
  CatalogValidationError,
} from '../domain/errors';
import type { CatalogApiPort } from '../ports/catalog-api-port';

interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

// The catalog's screens and sections are lazy: customFetch with the contract's paths keeps this
// adapter in their chunk (ADR-0023).
const call = (path: string, method: string, body?: unknown) =>
  customFetch<Res>(path, {
    method,
    ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
  });

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null && !Array.isArray(d);
const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const num = (v: unknown): number => (typeof v === 'number' ? v : 0);
const strOrNull = (v: unknown): string | null => (typeof v === 'string' && v !== '' ? v : null);
const dateOrNull = (v: unknown): Date | null => (typeof v === 'string' && v ? new Date(v) : null);
const items = (d: unknown): unknown[] => (isRec(d) && Array.isArray(d.items) ? d.items : []);

export function toError(res: Res): Error {
  const d = isRec(res.data) ? res.data : {};
  const code = str(d.code);
  if (code === 'validation_failed') {
    const errs = Array.isArray(d.errors) ? d.errors.filter(isRec) : [];
    return new CatalogValidationError(errs.map((e) => ({ field: str(e.field), code: str(e.code) })));
  }
  if (res.status === 401) return new UnauthenticatedError();
  if (res.status === 403) return new CatalogForbiddenError();
  if (res.status === 404) return new CatalogNotFoundError();
  if (code && (res.status === 409 || res.status === 422)) return new CatalogProblemError(code);
  return new ApiError(res.status);
}

async function ok(p: Promise<Res>, status = 200): Promise<Res> {
  const res = await p;
  if (res.status !== status) throw toError(res);
  return res;
}

function toSettings(v: unknown): CatalogSettings {
  const r = isRec(v) ? v : {};
  return { currency: str(r.currency) || 'ARS', version: num(r.version) };
}

function toProduct(v: unknown): Product {
  const r = isRec(v) ? v : {};
  return {
    id: str(r.id),
    name: str(r.name),
    sku: strOrNull(r.sku),
    description: str(r.description),
    priceMinor: num(r.price_minor),
    active: r.active !== false,
    version: num(r.version),
  };
}

function toLine(v: unknown): OrderLine {
  const r = isRec(v) ? v : {};
  return {
    kind: LINE_KINDS.find((k) => k === r.kind) ?? 'product',
    productId: strOrNull(r.product_id),
    name: str(r.name),
    sku: strOrNull(r.sku),
    unitMinor: num(r.unit_minor),
    quantity: num(r.quantity),
    amountMinor: num(r.amount_minor),
  };
}

export function toOrder(v: unknown): Order {
  const r = isRec(v) ? v : {};
  const pay = isRec(r.payment) ? r.payment : {};
  return {
    id: str(r.id),
    conversationId: str(r.conversation_id),
    contactId: str(r.contact_id),
    number: num(r.number),
    status: ORDER_STATUSES.find((s) => s === r.status) ?? 'draft',
    currency: str(r.currency),
    totalMinor: num(r.total_minor),
    payment: { method: pay.method === 'link' ? 'link' : 'none', url: strOrNull(pay.url) },
    messageId: strOrNull(r.message_id),
    sentAt: dateOrNull(r.sent_at),
    paidAt: dateOrNull(r.paid_at),
    paidNote: strOrNull(r.paid_note),
    createdBy: strOrNull(r.created_by),
    lines: Array.isArray(r.lines) ? r.lines.map(toLine) : [],
    version: num(r.version),
    createdAt: dateOrNull(r.created_at) ?? new Date(0),
  };
}

const productBody = (f: ProductFields) => ({
  name: f.name.trim(),
  sku: f.sku.trim() === '' ? null : f.sku.trim(),
  description: f.description.trim(),
  price_minor: f.priceMinor,
  active: f.active,
});

const lineBody = (l: LineDraft) =>
  l.kind === 'product'
    ? { kind: 'product', product_id: l.productId, quantity: l.quantity }
    : { kind: l.kind, label: l.label.trim(), amount_minor: Math.abs(l.amountMinor) };

const orderBody = (d: OrderDraft) => ({
  lines: d.lines.map(lineBody),
  payment: d.payment.method === 'link' ? { method: 'link', url: (d.payment.url ?? '').trim() } : { method: 'none' },
});

export class HttpCatalogApiAdapter implements CatalogApiPort {
  async settings(): Promise<CatalogSettings> {
    return toSettings((await ok(call('/api/v1/catalog/settings', 'GET'))).data);
  }

  async saveSettings(currency: string, version: number): Promise<CatalogSettings> {
    return toSettings((await ok(call('/api/v1/catalog/settings', 'PUT', { currency, version }))).data);
  }

  async products(q: string, active: boolean | null, cursor: string): Promise<ProductPage> {
    const p = new URLSearchParams();
    if (q.trim()) p.set('q', q.trim());
    if (active !== null) p.set('active', String(active));
    if (cursor) p.set('cursor', cursor);
    p.set('limit', '50');
    const d = (await ok(call(`/api/v1/catalog/products?${p.toString()}`, 'GET'))).data;
    return { items: items(d).map(toProduct), nextCursor: isRec(d) ? strOrNull(d.next_cursor) : null };
  }

  async createProduct(f: ProductFields): Promise<Product> {
    return toProduct((await ok(call('/api/v1/catalog/products', 'POST', productBody(f)), 201)).data);
  }

  async updateProduct(id: string, f: ProductFields, version: number): Promise<Product> {
    return toProduct((await ok(call(`/api/v1/catalog/products/${id}`, 'PATCH', { ...productBody(f), version }))).data);
  }

  async deleteProduct(id: string): Promise<void> {
    await ok(call(`/api/v1/catalog/products/${id}`, 'DELETE'), 204);
  }

  async conversationOrders(conversationId: string): Promise<Order[]> {
    return items((await ok(call(`/api/v1/conversations/${conversationId}/orders`, 'GET'))).data).map(toOrder);
  }

  async contactOrders(contactId: string): Promise<Order[]> {
    return items((await ok(call(`/api/v1/contacts/${contactId}/orders`, 'GET'))).data).map(toOrder);
  }

  async createOrder(conversationId: string, d: OrderDraft): Promise<Order> {
    return toOrder((await ok(call(`/api/v1/conversations/${conversationId}/orders`, 'POST', orderBody(d)), 201)).data);
  }

  async order(id: string): Promise<Order> {
    return toOrder((await ok(call(`/api/v1/orders/${id}`, 'GET'))).data);
  }

  async updateOrder(id: string, d: OrderDraft, version: number): Promise<Order> {
    return toOrder((await ok(call(`/api/v1/orders/${id}`, 'PATCH', { ...orderBody(d), version }))).data);
  }

  async sendOrder(id: string, text: string, version: number): Promise<Order> {
    return toOrder((await ok(call(`/api/v1/orders/${id}/send`, 'POST', { text, version }))).data);
  }

  async markPaid(id: string, note: string): Promise<Order> {
    const body = note.trim() ? { note: note.trim() } : {};
    return toOrder((await ok(call(`/api/v1/orders/${id}/mark-paid`, 'POST', body))).data);
  }

  async cancelOrder(id: string): Promise<Order> {
    return toOrder((await ok(call(`/api/v1/orders/${id}/cancel`, 'POST'))).data);
  }
}
