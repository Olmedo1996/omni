import type {
  CatalogSettings,
  Order,
  OrderDraft,
  PaymentProvider,
  Product,
  ProductFields,
  ProductPage,
  ProviderInput,
  ProviderSettings,
} from '../domain/catalog';

/** The catalog and the orders of conversations (spec 0067). */
export interface CatalogApiPort {
  settings(): Promise<CatalogSettings>;
  /** linkHours left out keeps its value (spec 0078). */
  saveSettings(currency: string, version: number, linkHours?: number): Promise<CatalogSettings>;
  /** Mercado Pago and Stripe, connected or not (catalog.manage). */
  paymentProviders(): Promise<ProviderSettings[]>;
  /** Version 0 connects the provider; empty keys keep the saved ones. */
  savePaymentProvider(p: PaymentProvider, input: ProviderInput, version: number): Promise<ProviderSettings>;
  deletePaymentProvider(p: PaymentProvider, version: number): Promise<void>;
  products(q: string, active: boolean | null, cursor: string): Promise<ProductPage>;
  createProduct(f: ProductFields): Promise<Product>;
  updateProduct(id: string, f: ProductFields, version: number): Promise<Product>;
  deleteProduct(id: string): Promise<void>;
  conversationOrders(conversationId: string): Promise<Order[]>;
  contactOrders(contactId: string): Promise<Order[]>;
  createOrder(conversationId: string, d: OrderDraft): Promise<Order>;
  order(id: string): Promise<Order>;
  updateOrder(id: string, d: OrderDraft, version: number): Promise<Order>;
  sendOrder(id: string, text: string, version: number): Promise<Order>;
  markPaid(id: string, note: string): Promise<Order>;
  cancelOrder(id: string): Promise<Order>;
}
