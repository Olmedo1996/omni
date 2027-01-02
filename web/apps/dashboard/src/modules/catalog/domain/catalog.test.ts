import { describe, expect, it } from 'vitest';

import {
  formatMoney,
  hasTestMode,
  isProviderMethod,
  moneyInput,
  type Order,
  orderMessage,
  parseMoney,
  providerCharges,
  sortOrders,
  validLink,
  validLinkHours,
} from './catalog';

describe('parseMoney', () => {
  it('reads whole amounts and both decimal marks', () => {
    expect(parseMoney('1500', 'ARS')).toBe(150000);
    expect(parseMoney('1.500', 'ARS')).toBe(150000);
    expect(parseMoney('1.500,50', 'ARS')).toBe(150050);
    expect(parseMoney('1,500.5', 'USD')).toBe(150050);
    expect(parseMoney('0,99', 'USD')).toBe(99);
  });

  it('has no decimals for a currency without them', () => {
    expect(parseMoney('15.000', 'PYG')).toBe(15000);
    expect(parseMoney('15000', 'PYG')).toBe(15000);
  });

  it('refuses what is not an amount', () => {
    expect(parseMoney('', 'ARS')).toBeNull();
    expect(parseMoney('-5', 'ARS')).toBeNull();
    expect(parseMoney('abc', 'ARS')).toBeNull();
  });

  it('round-trips with the input value', () => {
    expect(parseMoney(moneyInput(150050, 'ARS', 'es'), 'ARS')).toBe(150050);
    expect(moneyInput(150050, 'ARS', 'es')).toBe('1500,50');
    expect(moneyInput(150050, 'USD', 'en')).toBe('1500.50');
  });
});

describe('validLink', () => {
  it('takes https with a host only', () => {
    expect(validLink('https://pago.example.com/l/abc')).toBe(true);
    expect(validLink('http://pago.example.com')).toBe(false);
    expect(validLink('https://user:pw@pago.example.com')).toBe(false);
    expect(validLink('pago')).toBe(false);
  });
});

const order = (o: Partial<Order>): Order => ({
  id: 'o',
  conversationId: 'c',
  contactId: 'k',
  number: 1,
  status: 'draft',
  currency: 'USD',
  totalMinor: 2150000,
  payment: { method: 'link', url: 'https://pago.example.com/l/abc' },
  messageId: null,
  sentAt: null,
  expiresAt: null,
  paidAt: null,
  paidNote: null,
  createdBy: null,
  lines: [
    {
      kind: 'product',
      productId: 'p',
      name: 'Remera azul',
      sku: null,
      unitMinor: 1000000,
      quantity: 2,
      amountMinor: 2000000,
    },
    {
      kind: 'shipping',
      productId: null,
      name: 'Envío',
      sku: null,
      unitMinor: 150000,
      quantity: 1,
      amountMinor: 150000,
    },
  ],
  version: 1,
  createdAt: new Date(0),
  ...o,
});

describe('orderMessage', () => {
  it('lists each line, the total and the link', () => {
    const text = orderMessage(order({}), { title: (n) => `Pedido #${n}`, total: 'Total', pay: 'Pagar' }, 'en');
    expect(text.split('\n')).toEqual([
      'Pedido #1',
      `2 × Remera azul: ${formatMoney(2000000, 'USD', 'en')}`,
      `Envío: ${formatMoney(150000, 'USD', 'en')}`,
      `Total: ${formatMoney(2150000, 'USD', 'en')}`,
      'Pagar: https://pago.example.com/l/abc',
    ]);
  });

  it('has no link line without a link', () => {
    const text = orderMessage(
      order({ payment: { method: 'none', url: null } }),
      { title: () => 'P', total: 'T', pay: 'Pay' },
      'en',
    );
    expect(text).not.toContain('Pay');
  });

  it('leaves the place of a provider link, which the server fills when it sends', () => {
    const text = orderMessage(
      order({ payment: { method: 'stripe', url: null } }),
      { title: () => 'P', total: 'T', pay: 'Pay' },
      'en',
    );
    expect(text.split('\n').at(-1)).toBe('Pay: {{link}}');
  });
});

describe('sortOrders', () => {
  it('puts open orders first, newest first', () => {
    const list = [
      order({ id: 'a', number: 1, status: 'paid' }),
      order({ id: 'b', number: 2 }),
      order({ id: 'c', number: 3, status: 'sent' }),
    ];
    expect(sortOrders(list).map((o) => o.id)).toEqual(['c', 'b', 'a']);
  });
});

describe('providers of spec 0068', () => {
  it('knows which provider charges in which currency and which have test keys', () => {
    expect(providerCharges('bancard', 'pyg')).toBe(true);
    expect(providerCharges('pagopar', 'ARS')).toBe(false);
    expect(providerCharges('dlocalgo', 'ARS')).toBe(true);
    expect(providerCharges('dlocalgo', 'USD')).toBe(false);
    expect(providerCharges('stripe', 'USD')).toBe(true);
    expect(hasTestMode('bancard')).toBe(true);
    expect(hasTestMode('pagopar')).toBe(false);
    expect(isProviderMethod('dlocalgo')).toBe(true);
    expect(isProviderMethod('link')).toBe(false);
  });
});

describe('validLinkHours (spec 0078)', () => {
  it('takes whole hours from 1 to 720', () => {
    expect(validLinkHours(72)).toBe(true);
    expect(validLinkHours(1)).toBe(true);
    expect(validLinkHours(720)).toBe(true);
    expect(validLinkHours(0)).toBe(false);
    expect(validLinkHours(721)).toBe(false);
    expect(validLinkHours(1.5)).toBe(false);
  });
});
