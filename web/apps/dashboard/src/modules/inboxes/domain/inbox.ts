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

export interface Provider {
  key: string;
  fields: ProviderField[];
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
