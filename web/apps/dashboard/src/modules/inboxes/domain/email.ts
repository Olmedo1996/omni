/**
 * The email channel (spec 0035): a mailbox read by IMAP and answered by SMTP. The presets
 * fill the servers of the common providers; the admin can still change every value.
 */
export type MailSecurity = 'tls' | 'starttls' | 'none';

export const MAIL_SECURITIES: readonly MailSecurity[] = ['tls', 'starttls', 'none'];

export type MailPresetKey = 'gmail' | 'outlook' | 'yahoo' | 'icloud' | 'other';

export interface MailPreset {
  key: MailPresetKey;
  imap?: { host: string; port: number; security: MailSecurity };
  smtp?: { host: string; port: number; security: MailSecurity };
}

export const MAIL_PRESETS: readonly MailPreset[] = [
  {
    key: 'gmail',
    imap: { host: 'imap.gmail.com', port: 993, security: 'tls' },
    smtp: { host: 'smtp.gmail.com', port: 465, security: 'tls' },
  },
  {
    key: 'outlook',
    imap: { host: 'outlook.office365.com', port: 993, security: 'tls' },
    smtp: { host: 'smtp.office365.com', port: 587, security: 'starttls' },
  },
  {
    key: 'yahoo',
    imap: { host: 'imap.mail.yahoo.com', port: 993, security: 'tls' },
    smtp: { host: 'smtp.mail.yahoo.com', port: 465, security: 'tls' },
  },
  {
    key: 'icloud',
    imap: { host: 'imap.mail.me.com', port: 993, security: 'tls' },
    smtp: { host: 'smtp.mail.me.com', port: 587, security: 'starttls' },
  },
  { key: 'other' },
];

/** Values a preset sets on the form (config keys of the email provider). */
export function presetValues(key: MailPresetKey): Record<string, string> {
  const p = MAIL_PRESETS.find((x) => x.key === key);
  if (!p?.imap || !p.smtp) return {};
  return {
    imap_host: p.imap.host,
    imap_port: String(p.imap.port),
    imap_security: p.imap.security,
    smtp_host: p.smtp.host,
    smtp_port: String(p.smtp.port),
    smtp_security: p.smtp.security,
  };
}

/** The preset whose servers the values match, or "other". */
export function presetOf(values: Record<string, string>): MailPresetKey {
  for (const p of MAIL_PRESETS) {
    if (p.imap && values.imap_host === p.imap.host && values.smtp_host === p.smtp?.host) return p.key;
  }
  return 'other';
}

/**
 * The preset an address points to by its domain (gmail.com → gmail), when the servers were
 * not chosen yet; undefined for any other domain.
 */
export function presetForAddress(address: string): MailPresetKey | undefined {
  const domain = address.trim().toLowerCase().split('@')[1] ?? '';
  if (domain === 'gmail.com' || domain === 'googlemail.com') return 'gmail';
  if (['outlook.com', 'hotmail.com', 'live.com', 'msn.com'].includes(domain)) return 'outlook';
  if (domain.startsWith('yahoo.')) return 'yahoo';
  if (['icloud.com', 'me.com', 'mac.com'].includes(domain)) return 'icloud';
  return undefined;
}

/** Config keys the provider adds itself (where INBOX stood when connecting): never shown. */
export const EMAIL_INTERNAL_CONFIG: readonly string[] = ['start_uid_validity', 'start_uid'];
