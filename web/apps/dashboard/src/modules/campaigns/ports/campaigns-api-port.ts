import type {
  Campaign,
  CampaignAction,
  CampaignPage,
  Channel,
  Consent,
  ConsentEvent,
  ConsentMode,
  Draft,
  Keywords,
  Preview,
  RecipientPage,
  RecipientState,
  Report,
} from '../domain/campaign';

/** An approved template of an inbox, as the wizard picks one. */
export interface CampaignTemplate {
  name: string;
  language: string;
  category: string;
  body: string;
  variables: string[];
}

/** The state of an unsubscribe link of a campaign mail, outside the session. */
export interface UnsubscribeState {
  unsubscribed: boolean;
}

/** Campaigns, their report and the company's opt-out words (spec 0059). */
export interface CampaignsApiPort {
  list(cursor?: string): Promise<CampaignPage>;
  get(id: string): Promise<Campaign>;
  create(d: Draft): Promise<Campaign>;
  update(id: string, d: Draft, version: number): Promise<Campaign>;
  remove(id: string, version: number): Promise<void>;
  change(id: string, action: CampaignAction, version: number, scheduledAt?: Date | null): Promise<Campaign>;
  preview(filter: string, mode: ConsentMode, channel: Channel): Promise<Preview>;
  report(id: string): Promise<Report>;
  recipients(id: string, state: RecipientState, cursor?: string): Promise<RecipientPage>;
  templates(inboxId: string): Promise<CampaignTemplate[]>;
  keywords(): Promise<Keywords>;
  saveKeywords(k: Keywords): Promise<Keywords>;
  /** The consent of a contact (spec 0059 §5.3), by a person. */
  setConsent(contactId: string, status: Exclude<Consent, 'unknown'>, note: string): Promise<void>;
  consentEvents(contactId: string): Promise<ConsentEvent[]>;
  /** The unsubscribe link of a mail (spec 0059 PR 2), without a session: reading changes nothing. */
  unsubscribeState(token: string): Promise<UnsubscribeState>;
  unsubscribe(token: string): Promise<UnsubscribeState>;
}
