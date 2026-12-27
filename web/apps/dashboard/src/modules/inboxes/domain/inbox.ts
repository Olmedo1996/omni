import type { HealthState } from './health';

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
  /** Health of the connection (spec 0023); everyone who sees the inbox sees it. */
  healthState: HealthState;
  /** Hours without messages after which the inbox counts as silent; null when off. */
  silenceAlertHours: number | null;
  /** Whether new conversations are handed out by themselves to the connected members (spec 0027). */
  autoAssign: boolean;
  /** Most open or pending conversations of this inbox one person receives that way; null = no limit. */
  autoAssignMaxPerAgent: number | null;
  /** Kinds of file the inbox downloads from its customers (spec 0029); the rest only leave a note. */
  incomingFileKinds: FileKind[];
  /** People may answer up to 7 days after the customer's last message (Meta's human agent tag, spec 0051). */
  humanAgentTag: boolean;
  /** The public comments of the posts come into the conversations (spec 0061). */
  commentsEnabled: boolean;
}

/** One field a channel asks for, from GET /providers. */
export interface ProviderField {
  key: string;
  /** `secret` values are sent once, stored encrypted and never shown again. */
  kind: 'config' | 'secret';
  required: boolean;
  /** omni makes the value itself (a web widget's id and identity secret): never asked for. */
  generated: boolean;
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
  /** A mailbox read by IMAP and answered by SMTP (spec 0035): no webhook, a server form. */
  email?: boolean;
  /** Hours a person may answer with the human agent tag when the inbox turns it on (spec 0051); 0 = none. */
  humanAgentWindowHours?: number;
  /** The channel can bring the public comments of the account's posts (spec 0061). */
  comments?: boolean;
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
  /** Whether this person receives conversations of this inbox by themselves (spec 0027). */
  autoAssign: boolean;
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

/** Kinds of file an inbox may accept from its customers (spec 0029). */
export const FILE_KINDS = ['image', 'audio', 'video', 'document', 'archive'] as const;
export type FileKind = (typeof FILE_KINDS)[number];
/** What a new inbox accepts: everything but archives. */
export const DEFAULT_FILE_KINDS: readonly FileKind[] = ['image', 'audio', 'video', 'document'];

export interface InboxChanges {
  name?: string;
  replyPolicy?: ReplyPolicy;
  reopenWindowDays?: number;
  senderNameStyle?: SenderNameStyle;
  /** null or empty clears it. */
  businessName?: string | null;
  /** 1 to 168 turns the silence alert on; 0 turns it off. */
  silenceAlertHours?: number;
  /** Turns automatic assignment on or off; off keeps the current owners. */
  autoAssign?: boolean;
  /** 1 to 100 sets the limit per person; 0 removes it. */
  autoAssignMaxPerAgent?: number;
  /** The whole list of kinds of file the inbox accepts from its customers. */
  incomingFileKinds?: FileKind[];
  /** Turns Meta's human agent tag on or off (spec 0051). */
  humanAgentTag?: boolean;
  /** Takes the public comments of the posts, or stops (spec 0061). */
  commentsEnabled?: boolean;
}

export interface Reconnection {
  config: Record<string, string>;
  credentials: Record<string, string>;
}
