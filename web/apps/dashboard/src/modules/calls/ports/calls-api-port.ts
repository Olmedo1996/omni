import type { Call, CallFilter, CallPage, CallPermission, InboxCallSettings } from '../domain/calls';

/** WhatsApp calls (spec 0069). */
export interface CallsApiPort {
  /** What rings for the person and the call they are in. */
  live(): Promise<Call[]>;
  list(filter: CallFilter, cursor: string): Promise<CallPage>;
  get(id: string): Promise<Call>;
  /** Answers with the browser's session description; the first who answers takes it. */
  accept(id: string, sdpAnswer: string): Promise<Call>;
  reject(id: string): Promise<void>;
  /** Hangs up, or cancels a call the person started that still rings. */
  end(id: string): Promise<void>;
  /** Calls the customer of a conversation with the browser's offer. */
  start(conversationId: string, sdpOffer: string): Promise<Call>;
  permission(conversationId: string): Promise<CallPermission>;
  /** Sends the customer WhatsApp's request to call them. */
  requestPermission(conversationId: string): Promise<CallPermission>;
  inboxSettings(inboxId: string): Promise<InboxCallSettings>;
  saveInboxSettings(inboxId: string, s: InboxCallSettings): Promise<InboxCallSettings>;
  availability(): Promise<boolean>;
  setAvailability(accepts: boolean): Promise<boolean>;
}
