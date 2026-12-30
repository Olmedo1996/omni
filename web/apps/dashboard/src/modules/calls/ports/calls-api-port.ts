import type { Call, CallFilter, CallPage, InboxCallSettings } from '../domain/calls';

/** WhatsApp calls (spec 0069). */
export interface CallsApiPort {
  /** What rings for the person and the call they are in. */
  live(): Promise<Call[]>;
  list(filter: CallFilter, cursor: string): Promise<CallPage>;
  get(id: string): Promise<Call>;
  /** Answers with the browser's session description; the first who answers takes it. */
  accept(id: string, sdpAnswer: string): Promise<Call>;
  reject(id: string): Promise<void>;
  end(id: string): Promise<void>;
  inboxSettings(inboxId: string): Promise<InboxCallSettings>;
  saveInboxSettings(inboxId: string, s: InboxCallSettings): Promise<InboxCallSettings>;
  availability(): Promise<boolean>;
  setAvailability(accepts: boolean): Promise<boolean>;
}
