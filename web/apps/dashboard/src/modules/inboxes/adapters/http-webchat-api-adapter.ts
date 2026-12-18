import { getWebchatInstall, getWebchatSettings, rotateWebchatSecret, updateWebchatSettings } from '@omni/api-client';

import { ApiError } from '@/shared/http/api-error';

import { FIELD_MODES, type FieldMode, REPLY_TIMES, type WebchatInstall, type WebchatSettings } from '../domain/webchat';
import type { WebchatApiPort } from '../ports/webchat-api-port';
import { toError } from './http-inboxes-api-adapter';

interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null;
const str = (v: unknown): v is string => typeof v === 'string';

function ensure(res: Res, ok: number): Rec {
  if (res.status !== ok) throw toError(res);
  if (!isRec(res.data)) throw new ApiError(res.status);
  return res.data;
}

const mode = (v: unknown): FieldMode => FIELD_MODES.find((m) => m === v) ?? 'off';

function toSettings(res: Res): WebchatSettings {
  const d = ensure(res, 200);
  if (typeof d.version !== 'number' || !str(d.color)) throw new ApiError(res.status);
  return {
    version: d.version,
    color: d.color,
    welcomeTitle: str(d.welcome_title) ? d.welcome_title : '',
    welcomeTagline: str(d.welcome_tagline) ? d.welcome_tagline : '',
    replyTime: REPLY_TIMES.find((r) => r === d.reply_time) ?? 'few_minutes',
    position: d.position === 'left' ? 'left' : 'right',
    locale: d.locale === 'en' ? 'en' : 'es',
    prechatEnabled: d.prechat_enabled === true,
    prechatMessage: str(d.prechat_message) ? d.prechat_message : '',
    prechatName: mode(d.prechat_name),
    prechatEmail: mode(d.prechat_email),
    prechatPhone: mode(d.prechat_phone),
    emailCollect: d.email_collect === true,
    endConversation: d.end_conversation === true,
    allowedDomains: Array.isArray(d.allowed_domains) ? d.allowed_domains.filter(str) : [],
    hmacRequired: d.hmac_required === true,
    allowAttachments: d.allow_attachments !== false,
  };
}

function toInstall(res: Res): WebchatInstall {
  const d = ensure(res, 200);
  if (!str(d.key) || !str(d.widget_url) || !str(d.script) || !str(d.hmac_secret)) throw new ApiError(res.status);
  return {
    key: d.key,
    widgetUrl: d.widget_url,
    script: d.script,
    hmacSecret: d.hmac_secret,
    hmacPreviousUntil: str(d.hmac_previous_until) ? new Date(d.hmac_previous_until) : null,
  };
}

/** Implements the port with the client generated from the OpenAPI contract (ADR-0017). */
export class HttpWebchatApiAdapter implements WebchatApiPort {
  async getSettings(inboxId: string): Promise<WebchatSettings> {
    return toSettings((await getWebchatSettings(inboxId)) as Res);
  }

  async saveSettings(inboxId: string, s: WebchatSettings): Promise<WebchatSettings> {
    const res = await updateWebchatSettings(inboxId, {
      version: s.version,
      color: s.color,
      welcome_title: s.welcomeTitle,
      welcome_tagline: s.welcomeTagline,
      reply_time: s.replyTime,
      position: s.position,
      locale: s.locale,
      prechat_enabled: s.prechatEnabled,
      prechat_message: s.prechatMessage,
      prechat_name: s.prechatName,
      prechat_email: s.prechatEmail,
      prechat_phone: s.prechatPhone,
      email_collect: s.emailCollect,
      end_conversation: s.endConversation,
      allowed_domains: s.allowedDomains,
      hmac_required: s.hmacRequired,
      allow_attachments: s.allowAttachments,
    });
    return toSettings(res as Res);
  }

  async getInstall(inboxId: string): Promise<WebchatInstall> {
    return toInstall((await getWebchatInstall(inboxId)) as Res);
  }

  async rotateSecret(inboxId: string): Promise<WebchatInstall> {
    return toInstall((await rotateWebchatSecret(inboxId)) as Res);
  }
}
