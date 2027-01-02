// Texts that load with their lazy page instead of with the app (ADR-0023 budget). Only
// pages few people open, such as admin settings, belong here: the rest ships with the app.
// The replies texts (spec 0024) and the bulk actions texts (spec 0026) are here too: they load
// with the inbox, itself a lazy page. So do the automatic assignment texts (spec 0027), apart from
// the availability, which the user menu shows everywhere, the web chat settings (spec 0028) and the
// attachment and location texts (spec 0029), and the notices (spec 0030), which load with the
// bell. Automations (spec 0031) load with their settings pages and the inbox, and since then
// the inbox settings too: only their own pages use them. So do search (spec 0032), reports
// (spec 0033), SLA (spec 0034), the email card and composer (spec 0035) and two-step sign-in
// (spec 0036), which loads with the login, profile, members and sign-in settings pages, and
// contact merging (spec 0037), which loads with the contact page. The team settings pages'
// texts too: only the menu's ship with the app. Custom attributes and saved views (spec 0038)
// load with their settings page, the inbox, the contacts pages and the views in the menu.
// The AI (spec 0040) loads with its settings page and the inbox, and the knowledge base (spec
// 0041) with its own page, and the API keys (spec 0043) with the integrations page, and the
// audit log (spec 0050) with its settings page, and reminders (spec 0052) with the conversation
// panel and their own page, editing and deleting messages (spec 0055) with the inbox, and
// custom roles (spec 0056) with the roles and members pages, and the company's look (spec 0057)
// with its settings page, and campaigns (spec 0059) with their pages, the contact page and the
// inbox (a campaign as the sender of a message), and the sales pipeline (spec 0060) with its
// board, its settings, the contact page and the conversation panel, and the comments of posts
// (spec 0061) with the inbox, and the messages with options (spec 0062) with the inbox, the
// saved replies and the rules, and the conversation flows (spec 0063) with Automations, their
// builder and the inbox (the flow notice), and what the AI remembers of a contact (spec 0064)
// with the contact page and the conversation panel, and a contact's conversations by channel
// (spec 0065) with the contact page, and the sensitive data rules (spec 0066) with their settings
// page and the inbox (the mark on a message), and the catalog and orders (spec 0067) with their
// settings, the conversation panel, the contact page and the inbox (an order's lines), and
// WhatsApp calls (spec 0069) with their window, their list, the inbox settings and the inbox, and
// the first steps (spec 0071) with their settings page and the inbox (its hint with no channel).
// 0041) with its own page. Satisfaction surveys (spec 0042) load with the inbox settings, the
// reports, the conversation and the public survey page.
// The page imports `loadLazyTexts` from this file's module and calls it at module level, so
// the texts are there before its first render, in both languages.
import i18n from './index';

import { ai as enAi } from './locales/en/ai';
import { apikeys as enApikeys } from './locales/en/apikeys';
import { appearance as enAppearance } from './locales/en/appearance';
import { assignment as enAssignment } from './locales/en/assignment';
import { attachments as enAttachments } from './locales/en/attachments';
import { attributes as enAttributes } from './locales/en/attributes';
import { audit as enAudit } from './locales/en/audit';
import { automations as enAutomations } from './locales/en/automations';
import { bulk as enBulk } from './locales/en/bulk';
import { calls as enCalls } from './locales/en/calls';
import { campaigns as enCampaigns } from './locales/en/campaigns';
import { catalog as enCatalog } from './locales/en/catalog';
import { comments as enComments } from './locales/en/comments';
import { contactChannels as enContactChannels } from './locales/en/contact-channels';
import { contactMerge as enContactMerge } from './locales/en/contact-merge';
import { csat as enCsat } from './locales/en/csat';
import { deals as enDeals } from './locales/en/deals';
import { email as enEmail } from './locales/en/email';
import { flows as enFlows } from './locales/en/flows';
import { inboxHealth as enInboxHealth } from './locales/en/inbox-health';
import { inboxes as enInboxes } from './locales/en/inboxes';
import { knowledge as enKnowledge } from './locales/en/knowledge';
import { memories as enMemories } from './locales/en/memories';
import { messageChanges as enMessageChanges } from './locales/en/message-changes';
import { mfa as enMfa } from './locales/en/mfa';
import { notifications as enNotifications } from './locales/en/notifications';
import { onboarding as enOnboarding } from './locales/en/onboarding';
import { options as enOptions } from './locales/en/options';
import { privacy as enPrivacy } from './locales/en/privacy';
import { pwa as enPwa } from './locales/en/pwa';
import { reminders as enReminders } from './locales/en/reminders';
import { replies as enReplies } from './locales/en/replies';
import { reports as enReports } from './locales/en/reports';
import { roles as enRoles } from './locales/en/roles';
import { search as enSearch } from './locales/en/search';
import { sla as enSla } from './locales/en/sla';
import { ssoSettings as enSsoSettings } from './locales/en/sso-settings';
import { teamsSettings as enTeamsSettings } from './locales/en/teams-settings';
import { webchat as enWebchat } from './locales/en/webchat';
import { ai as esAi } from './locales/es/ai';
import { apikeys as esApikeys } from './locales/es/apikeys';
import { appearance as esAppearance } from './locales/es/appearance';
import { assignment as esAssignment } from './locales/es/assignment';
import { attachments as esAttachments } from './locales/es/attachments';
import { attributes as esAttributes } from './locales/es/attributes';
import { audit as esAudit } from './locales/es/audit';
import { automations as esAutomations } from './locales/es/automations';
import { bulk as esBulk } from './locales/es/bulk';
import { calls as esCalls } from './locales/es/calls';
import { campaigns as esCampaigns } from './locales/es/campaigns';
import { catalog as esCatalog } from './locales/es/catalog';
import { comments as esComments } from './locales/es/comments';
import { contactChannels as esContactChannels } from './locales/es/contact-channels';
import { contactMerge as esContactMerge } from './locales/es/contact-merge';
import { csat as esCsat } from './locales/es/csat';
import { deals as esDeals } from './locales/es/deals';
import { email as esEmail } from './locales/es/email';
import { flows as esFlows } from './locales/es/flows';
import { inboxHealth as esInboxHealth } from './locales/es/inbox-health';
import { inboxes as esInboxes } from './locales/es/inboxes';
import { knowledge as esKnowledge } from './locales/es/knowledge';
import { memories as esMemories } from './locales/es/memories';
import { messageChanges as esMessageChanges } from './locales/es/message-changes';
import { mfa as esMfa } from './locales/es/mfa';
import { notifications as esNotifications } from './locales/es/notifications';
import { onboarding as esOnboarding } from './locales/es/onboarding';
import { options as esOptions } from './locales/es/options';
import { privacy as esPrivacy } from './locales/es/privacy';
import { pwa as esPwa } from './locales/es/pwa';
import { reminders as esReminders } from './locales/es/reminders';
import { replies as esReplies } from './locales/es/replies';
import { reports as esReports } from './locales/es/reports';
import { roles as esRoles } from './locales/es/roles';
import { search as esSearch } from './locales/es/search';
import { sla as esSla } from './locales/es/sla';
import { ssoSettings as esSsoSettings } from './locales/es/sso-settings';
import { teamsSettings as esTeamsSettings } from './locales/es/teams-settings';
import { webchat as esWebchat } from './locales/es/webchat';

export const lazyTexts = {
  es: {
    ssoSettings: esSsoSettings,
    inboxHealth: esInboxHealth,
    replies: esReplies,
    bulk: esBulk,
    assignment: esAssignment,
    webchat: esWebchat,
    attachments: esAttachments,
    notifications: esNotifications,
    pwa: esPwa,
    automations: esAutomations,
    inboxes: esInboxes,
    search: esSearch,
    reports: esReports,
    sla: esSla,
    csat: esCsat,
    email: esEmail,
    mfa: esMfa,
    contactMerge: esContactMerge,
    // Merged into `teams`, whose menu texts ship with the app.
    teams: esTeamsSettings,
    attributes: esAttributes,
    ai: esAi,
    knowledge: esKnowledge,
    apikeys: esApikeys,
    audit: esAudit,
    onboarding: esOnboarding,
    privacy: esPrivacy,
    reminders: esReminders,
    // Merged into `conversations`: editing and deleting messages (spec 0055) load with the inbox.
    conversations: { ...esMessageChanges, ...esContactChannels },
    roles: esRoles,
    appearance: esAppearance,
    campaigns: esCampaigns,
    deals: esDeals,
    catalog: esCatalog,
    calls: esCalls,
    memories: esMemories,
    comments: esComments,
    options: esOptions,
    flows: esFlows,
  },
  en: {
    ssoSettings: enSsoSettings,
    inboxHealth: enInboxHealth,
    replies: enReplies,
    bulk: enBulk,
    assignment: enAssignment,
    webchat: enWebchat,
    attachments: enAttachments,
    notifications: enNotifications,
    pwa: enPwa,
    automations: enAutomations,
    inboxes: enInboxes,
    search: enSearch,
    reports: enReports,
    sla: enSla,
    csat: enCsat,
    email: enEmail,
    mfa: enMfa,
    contactMerge: enContactMerge,
    teams: enTeamsSettings,
    attributes: enAttributes,
    ai: enAi,
    knowledge: enKnowledge,
    apikeys: enApikeys,
    audit: enAudit,
    onboarding: enOnboarding,
    privacy: enPrivacy,
    reminders: enReminders,
    conversations: { ...enMessageChanges, ...enContactChannels },
    roles: enRoles,
    appearance: enAppearance,
    campaigns: enCampaigns,
    deals: enDeals,
    catalog: enCatalog,
    calls: enCalls,
    memories: enMemories,
    comments: enComments,
    options: enOptions,
    flows: enFlows,
  },
};

/** Adds the lazy texts to i18next. Safe to call more than once. */
export function loadLazyTexts(): void {
  for (const [lng, texts] of Object.entries(lazyTexts)) i18n.addResourceBundle(lng, 'translation', texts, true, true);
}
