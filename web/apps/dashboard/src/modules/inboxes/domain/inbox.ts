export type ReplyPolicy = 'open' | 'assignee_only';
export type SenderNameStyle = 'friendly' | 'professional';
export type ConnectionStatus = 'active' | 'disconnected';
export type MemberRole = 'admin' | 'supervisor' | 'agent';

/** The account an inbox listens on. Credentials never come back: only whether they are set. */
export interface Connection {
  provider: string;
  status: ConnectionStatus;
  /** The next fields only reach people who manage inboxes. */
  externalId?: string;
  config?: Record<string, string>;
  credentialsSet?: boolean;
  connectedAt: Date | null;
  disconnectedAt: Date | null;
  /** Only in the detail, the creation and the reconnection; null when it cannot be shown. */
  webhookUrl: string | null;
  /** What to type as the provider's "Verify token" (spec 0020); null when the channel has none. */
  verifyToken: string | null;
  /** `invalid` once the provider rejected the credentials while sending; a new token fixes it. */
  credentialsState: 'ok' | 'invalid';
  /**
   * Whether omni could register its webhook URL at the provider (spec 0021). Only for people who
   * manage inboxes and channels whose webhook omni registers itself; null otherwise.
   */
  webhookRegistration: WebhookRegistration | null;
}

export type WebhookRegistrationCode = 'url_rejected' | 'credentials_rejected' | 'unavailable';

export interface WebhookRegistration {
  state: 'pending' | 'registered' | 'failed';
  /** Why it failed; null unless failed. */
  code: WebhookRegistrationCode | null;
  /** When the last attempt ended; null while pending. */
  at: Date | null;
}

export interface Inbox {
  id: string;
  name: string;
  replyPolicy: ReplyPolicy;
  /** 0 = every message after a resolved conversation starts a new one. */
  reopenWindowDays: number;
  senderNameStyle: SenderNameStyle;
  businessName: string | null;
  version: number;
  archived: boolean;
  memberCount: number;
  /** `admin` manages it; `member` only sees it. */
  myAccess: 'admin' | 'member';
  connection: Connection;
  createdAt: Date;
}

/** One field a channel asks for, from GET /providers. */
export interface ProviderField {
  key: string;
  /** `secret` values are sent once, stored encrypted and never shown again. */
  kind: 'config' | 'secret';
  required: boolean;
}

/** What a channel supports (spec 0020); the screens adapt to these, never to the provider key. */
export interface ProviderCapabilities {
  /** 0 = no reply window. */
  replyWindowHours: number;
  templates: boolean;
  webhookVerification: boolean;
  /** 0 = only the general limit. */
  maxTextLength: number;
  /** omni registers its webhook URL at the provider itself (spec 0021): nothing to paste. */
  webhookRegistration: boolean;
}

export interface Provider {
  key: string;
  fields: ProviderField[];
  capabilities: ProviderCapabilities;
}

export interface InboxMember {
  userId: string;
  displayName: string;
  email: string;
  role: MemberRole;
  joinedAt: Date;
}

export interface NewInbox {
  provider: string;
  config: Record<string, string>;
  credentials: Record<string, string>;
  name: string;
  replyPolicy?: ReplyPolicy;
  reopenWindowDays?: number;
  senderNameStyle?: SenderNameStyle;
  businessName?: string | null;
  memberIds: string[];
}

export interface InboxChanges {
  name?: string;
  replyPolicy?: ReplyPolicy;
  reopenWindowDays?: number;
  senderNameStyle?: SenderNameStyle;
  /** null or empty clears it. */
  businessName?: string | null;
}

export interface Reconnection {
  config: Record<string, string>;
  credentials: Record<string, string>;
}
