// Settings and installation of a web widget inbox (spec 0028 §6).

export type FieldMode = 'off' | 'optional' | 'required';
export type ReplyTime = 'few_minutes' | 'few_hours' | 'one_day';
export type WidgetPosition = 'right' | 'left';
export type WidgetLocale = 'es' | 'en';

export const FIELD_MODES: readonly FieldMode[] = ['off', 'optional', 'required'];
export const REPLY_TIMES: readonly ReplyTime[] = ['few_minutes', 'few_hours', 'one_day'];

export interface WebchatSettings {
  /** 0 while the widget keeps the defaults; a change sends back the version it was loaded with. */
  version: number;
  color: string;
  welcomeTitle: string;
  welcomeTagline: string;
  replyTime: ReplyTime;
  position: WidgetPosition;
  locale: WidgetLocale;
  prechatEnabled: boolean;
  prechatMessage: string;
  prechatName: FieldMode;
  prechatEmail: FieldMode;
  prechatPhone: FieldMode;
  /** Ask an anonymous visitor for an email after the first message. */
  emailCollect: boolean;
  /** The visitor may end the conversation from the widget. */
  endConversation: boolean;
  /** Host names; "*.example.com" also allows subdomains. Empty allows any site. */
  allowedDomains: string[];
  hmacRequired: boolean;
  /** Visitors may attach files, of the kinds the inbox accepts (spec 0029). */
  allowAttachments: boolean;
}

export interface WebchatInstall {
  /** Public: it goes in the site's page. */
  key: string;
  widgetUrl: string;
  /** The snippet to paste before the end of the body. */
  script: string;
  /** Signs a visitor's identifier on the site's server. Shown only to admins. */
  hmacSecret: string;
  /** Until when the previous secret still verifies, after a rotation. */
  hmacPreviousUntil: Date | null;
}

const HEX = /^#[0-9a-fA-F]{6}$/;
const HOST = /^(\*\.)?([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)*[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(:\d{1,5})?$/;

export const isColor = (v: string) => HEX.test(v);

/**
 * The allowed sites as the admin typed them, one per line or separated by commas: trimmed,
 * lower case, without scheme or path, without repeats. `invalid` lists what is not a host.
 */
export function parseDomains(text: string): { domains: string[]; invalid: string[] } {
  const domains: string[] = [];
  const invalid: string[] = [];
  for (const raw of text.split(/[\s,]+/)) {
    let v = raw.trim().toLowerCase();
    if (v === '') continue;
    v = v.replace(/^[a-z]+:\/\//, '').replace(/\/.*$/, '');
    if (!HOST.test(v)) invalid.push(raw.trim());
    else if (!domains.includes(v)) domains.push(v);
  }
  return { domains, invalid };
}
