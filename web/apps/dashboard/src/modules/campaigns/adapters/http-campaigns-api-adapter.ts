import { customFetch } from '@omni/api-client/custom-fetch';

import { ApiError, UnauthenticatedError } from '@/shared/http/api-error';

import type {
  Campaign,
  CampaignAction,
  CampaignPage,
  CampaignStatus,
  Channel,
  ConsentEvent,
  ConsentMode,
  Draft,
  Keywords,
  Preview,
  Recipient,
  RecipientPage,
  RecipientState,
  Report,
  Variable,
} from '../domain/campaign';
import { STATUSES } from '../domain/campaign';
import {
  CampaignConflictError,
  CampaignForbiddenError,
  CampaignStateError,
  CampaignValidationError,
  UnsubscribeNotFoundError,
} from '../domain/errors';
import type { CampaignsApiPort, CampaignTemplate, UnsubscribeState } from '../ports/campaigns-api-port';

interface Res {
  status: number;
  data: unknown;
  headers: Headers;
}

// The campaign screens are lazy: customFetch with the contract's paths keeps this adapter in
// their chunk (ADR-0023).
const call = (path: string, method: string, body?: unknown) =>
  customFetch<Res>(path, {
    method,
    ...(body === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }),
  });

type Rec = Record<string, unknown>;
const isRec = (d: unknown): d is Rec => typeof d === 'object' && d !== null && !Array.isArray(d);
const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const num = (v: unknown): number => (typeof v === 'number' ? v : 0);
const strOrNull = (v: unknown): string | null => (typeof v === 'string' && v !== '' ? v : null);
const dateOrNull = (v: unknown): Date | null => (typeof v === 'string' && v ? new Date(v) : null);
const strs = (v: unknown): string[] => (Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []);

export function toError(res: Res): Error {
  const d = isRec(res.data) ? res.data : {};
  const code = str(d.code);
  if (code === 'validation_failed') {
    const errs = Array.isArray(d.errors) ? d.errors.filter(isRec) : [];
    return new CampaignValidationError(errs.map((e) => ({ field: str(e.field), code: str(e.code) })));
  }
  if (code === 'version_conflict') return new CampaignConflictError();
  if (code === 'campaign_invalid_transition' || code === 'campaign_not_editable') return new CampaignStateError();
  if (res.status === 401) return new UnauthenticatedError();
  if (res.status === 403) return new CampaignForbiddenError();
  return new ApiError(res.status);
}

async function ok(p: Promise<Res>, status = 200): Promise<Res> {
  const res = await p;
  if (res.status !== status) throw toError(res);
  return res;
}

function toVariables(v: unknown): Record<string, Variable> {
  const out: Record<string, Variable> = {};
  if (!isRec(v)) return out;
  for (const [k, x] of Object.entries(v)) {
    if (!isRec(x)) continue;
    out[k] = typeof x.field === 'string' && x.field ? { field: x.field } : { text: str(x.text) };
  }
  return out;
}

export function toCampaign(d: unknown): Campaign {
  const r = isRec(d) ? d : {};
  const status = STATUSES.includes(r.status as CampaignStatus) ? (r.status as CampaignStatus) : 'draft';
  return {
    id: str(r.id),
    name: str(r.name),
    inboxId: str(r.inbox_id),
    channel: r.channel === 'email' ? 'email' : 'whatsapp',
    templateName: str(r.template_name),
    templateLanguage: str(r.template_language),
    variables: toVariables(r.variables),
    emailSubject: str(r.email_subject),
    emailBody: str(r.email_body),
    audienceFilter: str(r.audience_filter),
    consentMode: r.consent_mode === 'not_revoked' ? 'not_revoked' : 'granted',
    ratePerMinute: num(r.rate_per_minute),
    status,
    scheduledAt: dateOrNull(r.scheduled_at),
    startedAt: dateOrNull(r.started_at),
    finishedAt: dateOrNull(r.finished_at),
    pauseReason: strOrNull(r.pause_reason),
    version: num(r.version),
    createdAt: new Date(str(r.created_at)),
  };
}

function draftBody(d: Draft) {
  const mail = d.channel === 'email';
  return {
    name: d.name,
    inbox_id: d.inboxId,
    channel: d.channel,
    // Each channel sends only its own message: the backend refuses the other's fields.
    template_name: mail ? '' : d.templateName,
    template_language: mail ? '' : d.templateLanguage,
    variables: mail ? {} : d.variables,
    email_subject: mail ? d.emailSubject : '',
    email_body: mail ? d.emailBody : '',
    audience_filter: d.audienceFilter,
    consent_mode: d.consentMode,
    rate_per_minute: d.ratePerMinute,
  };
}

function toRecipient(d: unknown): Recipient {
  const r = isRec(d) ? d : {};
  const s = str(r.status);
  return {
    id: str(r.id),
    contactId: str(r.contact_id),
    contactName: str(r.contact_name),
    status: s === 'sending' || s === 'sent' || s === 'failed' || s === 'skipped' ? s : 'pending',
    reason: strOrNull(r.reason),
    conversationId: strOrNull(r.conversation_id),
    sentAt: dateOrNull(r.sent_at),
    delivery: str(r.delivery),
    replied: r.replied === true,
  };
}

function toUnsubscribe(res: Res): UnsubscribeState {
  if (res.status === 404) throw new UnsubscribeNotFoundError();
  if (res.status !== 200) throw new ApiError(res.status);
  const r = isRec(res.data) ? res.data : {};
  return { unsubscribed: r.unsubscribed === true };
}

function toKeywords(d: unknown): Keywords {
  const r = isRec(d) ? d : {};
  return {
    optOut: strs(r.opt_out_words),
    optOutReply: str(r.opt_out_reply),
    optIn: strs(r.opt_in_words),
    optInReply: str(r.opt_in_reply),
    version: num(r.version),
  };
}

export class HttpCampaignsApiAdapter implements CampaignsApiPort {
  async list(cursor?: string): Promise<CampaignPage> {
    const q = new URLSearchParams({ limit: '50' });
    if (cursor) q.set('cursor', cursor);
    const d = (await ok(call(`/api/v1/campaigns?${q.toString()}`, 'GET'))).data;
    const r = isRec(d) ? d : {};
    return { items: Array.isArray(r.items) ? r.items.map(toCampaign) : [], nextCursor: strOrNull(r.next_cursor) };
  }

  async get(id: string): Promise<Campaign> {
    return toCampaign((await ok(call(`/api/v1/campaigns/${id}`, 'GET'))).data);
  }

  async create(d: Draft): Promise<Campaign> {
    return toCampaign((await ok(call('/api/v1/campaigns', 'POST', draftBody(d)), 201)).data);
  }

  async update(id: string, d: Draft, version: number): Promise<Campaign> {
    return toCampaign((await ok(call(`/api/v1/campaigns/${id}`, 'PUT', { ...draftBody(d), version }))).data);
  }

  async remove(id: string, version: number): Promise<void> {
    await ok(call(`/api/v1/campaigns/${id}?version=${version}`, 'DELETE'), 204);
  }

  async change(id: string, action: CampaignAction, version: number, scheduledAt?: Date | null): Promise<Campaign> {
    const body = { action, version, scheduled_at: scheduledAt ? scheduledAt.toISOString() : null };
    return toCampaign((await ok(call(`/api/v1/campaigns/${id}/status`, 'POST', body))).data);
  }

  async preview(filter: string, mode: ConsentMode, channel: Channel): Promise<Preview> {
    const d = (
      await ok(
        call('/api/v1/campaigns/audience-preview', 'POST', { audience_filter: filter, consent_mode: mode, channel }),
      )
    ).data;
    const r = isRec(d) ? d : {};
    return {
      total: num(r.total),
      blocked: num(r.blocked),
      noPhone: num(r.no_phone),
      noEmail: num(r.no_email),
      granted: num(r.granted),
      unknown: num(r.unknown),
      revoked: num(r.revoked),
      receivers: num(r.receivers),
    };
  }

  async report(id: string): Promise<Report> {
    const d = (await ok(call(`/api/v1/campaigns/${id}/report`, 'GET'))).data;
    const r = isRec(d) ? d : {};
    const reasons: Record<string, number> = {};
    if (isRec(r.reasons)) for (const [k, v] of Object.entries(r.reasons)) reasons[k] = num(v);
    return {
      campaign: toCampaign(r.campaign),
      total: num(r.total),
      pending: num(r.pending),
      sending: num(r.sending),
      sent: num(r.sent),
      failed: num(r.failed),
      skipped: num(r.skipped),
      delivered: num(r.delivered),
      read: num(r.read),
      replied: num(r.replied),
      reasons,
    };
  }

  async recipients(id: string, state: RecipientState, cursor?: string): Promise<RecipientPage> {
    const q = new URLSearchParams({ limit: '50' });
    if (state) q.set('state', state);
    if (cursor) q.set('cursor', cursor);
    const d = (await ok(call(`/api/v1/campaigns/${id}/recipients?${q.toString()}`, 'GET'))).data;
    const r = isRec(d) ? d : {};
    return { items: Array.isArray(r.items) ? r.items.map(toRecipient) : [], nextCursor: strOrNull(r.next_cursor) };
  }

  async templates(inboxId: string): Promise<CampaignTemplate[]> {
    const out: CampaignTemplate[] = [];
    let cursor: string | null = null;
    // A few pages at most: a business account rarely has more than a few hundred templates.
    for (let i = 0; i < 5; i++) {
      const q: string = cursor ? `?cursor=${encodeURIComponent(cursor)}` : '';
      const d = (await ok(call(`/api/v1/inboxes/${inboxId}/templates${q}`, 'GET'))).data;
      const r = isRec(d) ? d : {};
      for (const t of Array.isArray(r.items) ? r.items.filter(isRec) : []) {
        out.push({
          name: str(t.name),
          language: str(t.language),
          category: str(t.category),
          body: str(t.body),
          variables: strs(t.variables),
        });
      }
      cursor = strOrNull(r.next_cursor);
      if (!cursor) break;
    }
    return out;
  }

  async unsubscribeState(token: string): Promise<UnsubscribeState> {
    return toUnsubscribe(await call(`/api/public/v1/unsubscribe/${encodeURIComponent(token)}`, 'GET'));
  }

  async unsubscribe(token: string): Promise<UnsubscribeState> {
    return toUnsubscribe(await call(`/api/public/v1/unsubscribe/${encodeURIComponent(token)}`, 'POST'));
  }

  async keywords(): Promise<Keywords> {
    return toKeywords((await ok(call('/api/v1/tenant/marketing', 'GET'))).data);
  }

  async saveKeywords(k: Keywords): Promise<Keywords> {
    const body = {
      opt_out_words: k.optOut,
      opt_out_reply: k.optOutReply,
      opt_in_words: k.optIn,
      opt_in_reply: k.optInReply,
      version: k.version,
    };
    return toKeywords((await ok(call('/api/v1/tenant/marketing', 'PUT', body))).data);
  }

  async setConsent(contactId: string, status: 'granted' | 'revoked', note: string): Promise<void> {
    await ok(call(`/api/v1/contacts/${contactId}/consent`, 'PUT', note ? { status, note } : { status }));
  }

  async consentEvents(contactId: string): Promise<ConsentEvent[]> {
    const d = (await ok(call(`/api/v1/contacts/${contactId}/consent-events`, 'GET'))).data;
    const r = isRec(d) ? d : {};
    return (Array.isArray(r.items) ? r.items.filter(isRec) : []).map((e) => ({
      id: str(e.id),
      status: e.status === 'revoked' ? 'revoked' : 'granted',
      source: str(e.source),
      actorName: isRec(e.actor) ? strOrNull(e.actor.display_name) : null,
      note: strOrNull(e.note),
      createdAt: new Date(str(e.created_at)),
    }));
  }
}
