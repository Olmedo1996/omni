import type { CustomRoleRef } from './custom-role';
import type { Role } from './role';

export interface Member {
  userId: string;
  displayName: string;
  email: string;
  role: Role;
  /** Their custom role (spec 0056); role is then agent. */
  customRole?: CustomRoleRef | null;
  joinedAt: Date;
  /** Whether two-step sign-in is on; only admins see it (spec 0036), undefined otherwise. */
  mfaEnabled?: boolean;
}

export type InvitationStatus = 'pending' | 'expired';

export interface Invitation {
  id: string;
  email: string;
  role: Role;
  status: InvitationStatus;
  /** Who invited (null user id when that account no longer exists). */
  invitedBy: { userId: string | null; displayName: string };
  expiresAt: Date;
  /** null while the first email is still being sent. */
  lastSentAt: Date | null;
}

export type AccountState = 'none' | 'unverified' | 'verified';

/** What the invitation page shows before accepting. */
export interface InvitationPreview {
  tenantName: string;
  inviterName: string;
  email: string;
  role: Role;
  accountState: AccountState;
}

export interface NewAccount {
  displayName: string;
  password: string;
}

/** The first admin and company of an installation (/setup). */
export interface SetupInput {
  code: string;
  email: string;
  displayName: string;
  password: string;
  tenantName: string;
  timeZone?: string;
}
