import type { Delivery, Webhook, WebhookInput } from '../domain/webhooks';

/** What the webhooks tab needs from the backend (spec 0043 §7). */
export interface OutgoingWebhooksApiPort {
  list(): Promise<Webhook[]>;
  create(w: WebhookInput): Promise<{ webhook: Webhook; secret: string }>;
  update(id: string, version: number, w: WebhookInput): Promise<Webhook>;
  remove(id: string): Promise<void>;
  rotate(id: string, version: number): Promise<{ webhook: Webhook; secret: string }>;
  resume(id: string): Promise<Webhook>;
  test(id: string): Promise<Delivery>;
  deliveries(id: string, cursor?: string): Promise<{ items: Delivery[]; next: string | null }>;
  redeliver(id: string, delivery: string): Promise<Delivery>;
}
