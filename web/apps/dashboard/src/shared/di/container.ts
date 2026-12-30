// Composition root (ADR-0036): here, and only here, adapters are instantiated and wired to the
// use cases. No DI library. Each module adds its factory when it needs one. This file is the
// only place outside a module allowed to import the module's adapters and use cases.

import type { AiApiPort } from '@/modules/ai/ports/ai-api-port';
import type { ApiKeysApiPort } from '@/modules/apikeys/ports/apikeys-api-port';
import type { OutgoingWebhooksApiPort } from '@/modules/apikeys/ports/webhooks-api-port';
import type { AssignmentsApiPort } from '@/modules/assignments/ports/assignments-api-port';
import type { AttributesApiPort } from '@/modules/attributes/ports/attributes-api-port';
import type { AuditApiPort } from '@/modules/audit/ports/audit-api-port';
import type { AutomationsApiPort } from '@/modules/automations/ports/automations-api-port';
import type { CallsApiPort } from '@/modules/calls/ports/calls-api-port';
import type { CampaignsApiPort } from '@/modules/campaigns/ports/campaigns-api-port';
import type { CatalogApiPort } from '@/modules/catalog/ports/catalog-api-port';
import {
  type AddNote,
  type BlockContact,
  type CreateContact,
  createAddNote,
  createBlockContact,
  createCreateContact,
  createDeleteContact,
  createDeleteNote,
  createEditNote,
  createEraseContact,
  createGetContact,
  createListContacts,
  createListHistory,
  createListNotes,
  createRestoreContact,
  createUnblockContact,
  createUpdateContact,
  type DeleteContact,
  type DeleteNote,
  type EditNote,
  type EraseContact,
  type GetContact as GetContactUseCase,
  type ListContacts,
  type ListHistory,
  type ListNotes,
  type RestoreContact,
  type UnblockContact,
  type UpdateContact,
} from '@/modules/contacts/application/use-cases/contacts';
import type { ContactsApiPort } from '@/modules/contacts/ports/contacts-api-port';
import type { ConversationsApiPort } from '@/modules/conversations/ports/conversations-api-port';
import type { CsatApiPort } from '@/modules/csat/ports/csat-api-port';
import type { DealsApiPort } from '@/modules/deals/ports/deals-api-port';
import type { FlowsApiPort } from '@/modules/flows/ports/flows-api-port';
import { HttpIdentityApiAdapter } from '@/modules/identity/adapters/http-identity-api-adapter';
import { installMfaRequiredRedirect } from '@/modules/identity/adapters/mfa-required';
import { type ChangePassword, createChangePassword } from '@/modules/identity/application/use-cases/change-password';
import { createForgotPassword, type ForgotPassword } from '@/modules/identity/application/use-cases/forgot-password';
import { createGetCurrentUser, type GetCurrentUser } from '@/modules/identity/application/use-cases/get-current-user';
import { createLogin, type Login } from '@/modules/identity/application/use-cases/login';
import { createLogout, type Logout } from '@/modules/identity/application/use-cases/logout';
import {
  createResendVerification,
  type ResendVerification,
} from '@/modules/identity/application/use-cases/resend-verification';
import { createResetPassword, type ResetPassword } from '@/modules/identity/application/use-cases/reset-password';
import {
  createListSessions,
  createRevokeOtherSessions,
  createRevokeSession,
  type ListSessions,
  type RevokeOtherSessions,
  type RevokeSession,
} from '@/modules/identity/application/use-cases/sessions';
import { createSignup, type Signup } from '@/modules/identity/application/use-cases/signup';
import { createUpdateProfile, type UpdateProfile } from '@/modules/identity/application/use-cases/update-profile';
import { createVerifyEmail, type VerifyEmail } from '@/modules/identity/application/use-cases/verify-email';
import type { IdentityApiPort } from '@/modules/identity/ports/identity-api-port';
import type { MfaApiPort } from '@/modules/identity/ports/mfa-api-port';
import {
  type AddInboxMembers,
  type ArchiveInbox,
  type CreateInbox,
  createAddInboxMembers,
  createArchiveInbox,
  createCreateInbox,
  createDisconnectInbox,
  createGetInbox,
  createListEmailOAuthProviders,
  createListInboxes,
  createListInboxMembers,
  createListProviders,
  createReconnectInbox,
  createRegisterInboxWebhook,
  createRemoveInboxMember,
  createReplaceInboxCredentials,
  createStartEmailOAuth,
  createUpdateInbox,
  createUpdateInboxMember,
  type DisconnectInbox,
  type GetInbox,
  type ListEmailOAuthProviders,
  type ListInboxes,
  type ListInboxMembers,
  type ListProviders,
  type ReconnectInbox,
  type RegisterInboxWebhook,
  type RemoveInboxMember,
  type ReplaceInboxCredentials,
  type StartEmailOAuth,
  type UpdateInbox,
  type UpdateInboxMember,
} from '@/modules/inboxes/application/use-cases/inboxes';
import type { InboxesApiPort } from '@/modules/inboxes/ports/inboxes-api-port';
import type { WebchatApiPort } from '@/modules/inboxes/ports/webchat-api-port';
import type { WebhooksApiPort } from '@/modules/inboxes/ports/webhooks-api-port';
import type { KnowledgeApiPort } from '@/modules/knowledge/ports/knowledge-api-port';
import type { NotificationsApiPort } from '@/modules/notifications/ports/notifications-api-port';
import type { PrivacyApiPort } from '@/modules/privacy/ports/privacy-api-port';
import type { RemindersApiPort } from '@/modules/reminders/ports/reminders-api-port';
import type { RepliesApiPort } from '@/modules/replies/ports/replies-api-port';
import type { ReportsApiPort } from '@/modules/reports/ports/reports-api-port';
import type { SearchApiPort } from '@/modules/search/ports/search-api-port';
import type { SlaApiPort } from '@/modules/sla/ports/sla-api-port';
import { HttpSsoApiAdapter } from '@/modules/sso/adapters/http-sso-api-adapter';
import { installSsoRequiredRedirect } from '@/modules/sso/adapters/sso-required';
import type { SsoApiPort } from '@/modules/sso/ports/sso-api-port';
import {
  type AddTeamMembers,
  type CreateTeam,
  createAddTeamMembers,
  createCreateTeam,
  createDeleteTeam,
  createGetTeam,
  createListTeamMembers,
  createListTeams,
  createRemoveTeamMember,
  createUpdateTeam,
  type DeleteTeam,
  type GetTeam,
  type ListTeamMembers,
  type ListTeams,
  type RemoveTeamMember,
  type UpdateTeam,
} from '@/modules/teams/application/use-cases/teams';
import type { TeamsApiPort } from '@/modules/teams/ports/teams-api-port';
import { HttpTenancyApiAdapter } from '@/modules/tenancy/adapters/http-tenancy-api-adapter';
import { SessionStorageTokenStore } from '@/modules/tenancy/adapters/session-storage-token-store';
import {
  type ChangeRole,
  createChangeRole,
  createGetTenant,
  createInvite,
  createLeaveTenant,
  createListInvitations,
  createListMembers,
  createRemoveMember,
  createResendInvitation,
  createResetMemberMfa,
  createRevokeInvitation,
  createUpdateTenant,
  type GetTenant,
  type Invite,
  type LeaveTenant,
  type ListInvitations,
  type ListMembers,
  type RemoveMember,
  type ResendInvitation,
  type ResetMemberMfa,
  type RevokeInvitation,
  type UpdateTenant,
} from '@/modules/tenancy/application/use-cases/company';
import {
  type AcceptInvitation,
  type AcceptInvitationNew,
  createAcceptInvitation,
  createAcceptInvitationNew,
  createForgetInvitation,
  createGetSetupStatus,
  createLogoutForInvitation,
  createOpenInvitation,
  createRunSetup,
  type ForgetInvitation,
  type GetSetupStatus,
  type LogoutForInvitation,
  type OpenInvitation,
  type RunSetup,
} from '@/modules/tenancy/application/use-cases/join';
import {
  type CreateTenant,
  createCreateTenant,
  createEnsureActiveTenant,
  createListMyTenants,
  createSwitchTenant,
  type EnsureActiveTenant,
  type ListMyTenants,
  type SwitchTenant,
} from '@/modules/tenancy/application/use-cases/my-tenants';
import type { AppearanceApiPort } from '@/modules/tenancy/ports/appearance-api-port';
import type { RolesApiPort } from '@/modules/tenancy/ports/roles-api-port';
import type { InvitationTokenStore, SessionPort } from '@/modules/tenancy/ports/session-port';
import type { TenancyApiPort } from '@/modules/tenancy/ports/tenancy-api-port';
import { lazyPort } from './lazy-port';

export interface Container {
  /** The inbox calls the port directly: each one is a single request with no rule of its own. */
  conversations: ConversationsApiPort;
  /** Two-step sign-in (spec 0036): plain calls, loaded with the pages that use them. */
  mfa: MfaApiPort;
  /** Canned replies and macros (spec 0024): plain calls, no use cases of their own. */
  replies: RepliesApiPort;
  /** Availability and the queue of automatic assignment (spec 0027): plain calls. */
  assignments: AssignmentsApiPort;
  /** Automation rules and the automatic replies of inboxes (spec 0031): plain calls, admins only. */
  automations: AutomationsApiPort;
  /** Search of conversations, messages and contacts (spec 0032): plain reads. */
  search: SearchApiPort;
  /** Reports and live metrics (spec 0033): plain reads. */
  reports: ReportsApiPort;
  /** SLA policies, the SLA of a conversation and its report (spec 0034): plain calls. */
  sla: SlaApiPort;
  /** Custom roles (spec 0056). */
  roles: RolesApiPort;
  /** The company's look (spec 0057). */
  appearance: AppearanceApiPort;
  apiKeys: ApiKeysApiPort;
  /** The company audit log (spec 0050): plain reads, admins only. */
  audit: AuditApiPort;
  /** The rules that hide sensitive data (spec 0066), admins only. */
  privacy: PrivacyApiPort;
  /** Campaigns, their report, opt-out words and the consent of contacts (spec 0059). */
  campaigns: CampaignsApiPort;
  /** Pipelines, their board and the deals (spec 0060). */
  deals: DealsApiPort;
  /** The catalog and the orders of conversations (spec 0067). */
  catalog: CatalogApiPort;
  /** WhatsApp calls (spec 0069). */
  calls: CallsApiPort;
  /** Conversation flows and Probar (spec 0063): plain calls, admins only. */
  flows: FlowsApiPort;
  /** Outgoing webhooks of the company (spec 0043): plain calls. */
  outgoingWebhooks: OutgoingWebhooksApiPort;
  csat: CsatApiPort;
  /** Reminders of a person about a conversation (spec 0052): plain calls. */
  reminders: RemindersApiPort;
  /** Custom attributes and saved views (spec 0038). */
  attributes: AttributesApiPort;
  /** The AI foundation (spec 0040): settings for admins, the actions of a conversation. */
  ai: AiApiPort;
  /** The knowledge base (spec 0041): plain calls. */
  knowledge: KnowledgeApiPort;
  /** Webhook diagnostics of an inbox (spec 0017); used directly, no use-case wrappers. */
  webhooks: WebhooksApiPort;
  /** The person's notices, preferences and browser pushes (spec 0030): plain calls. */
  notifications: NotificationsApiPort;
  /** Settings and installation of a web widget inbox (spec 0028); used directly. */
  webchat: WebchatApiPort;
  contacts: {
    list: ListContacts;
    get: GetContactUseCase;
    create: CreateContact;
    update: UpdateContact;
    block: BlockContact;
    unblock: UnblockContact;
    delete: DeleteContact;
    restore: RestoreContact;
    erase: EraseContact;
    listNotes: ListNotes;
    addNote: AddNote;
    editNote: EditNote;
    deleteNote: DeleteNote;
    listHistory: ListHistory;
    /** Merging two contacts (spec 0037): plain calls, loaded with the contact page. */
    previewMerge: ContactsApiPort['previewMerge'];
    merge: ContactsApiPort['merge'];
    listMerges: ContactsApiPort['listMerges'];
    undoMerge: ContactsApiPort['undoMerge'];
    /** Possible duplicates and the contact settings (spec 0065): plain calls. */
    listDuplicates: ContactsApiPort['listDuplicates'];
    contactDuplicates: ContactsApiPort['contactDuplicates'];
    dismissDuplicate: ContactsApiPort['dismissDuplicate'];
    getSettings: ContactsApiPort['getSettings'];
    saveSettings: ContactsApiPort['saveSettings'];
    /** What the AI remembers of a contact (spec 0064): plain calls. */
    listMemories: ContactsApiPort['listMemories'];
    addMemory: ContactsApiPort['addMemory'];
    editMemory: ContactsApiPort['editMemory'];
    deleteMemory: ContactsApiPort['deleteMemory'];
  };
  inboxes: {
    listProviders: ListProviders;
    listInboxes: ListInboxes;
    getInbox: GetInbox;
    createInbox: CreateInbox;
    updateInbox: UpdateInbox;
    listMembers: ListInboxMembers;
    addMembers: AddInboxMembers;
    removeMember: RemoveInboxMember;
    updateMember: UpdateInboxMember;
    disconnect: DisconnectInbox;
    reconnect: ReconnectInbox;
    replaceCredentials: ReplaceInboxCredentials;
    registerWebhook: RegisterInboxWebhook;
    archive: ArchiveInbox;
    listEmailOAuthProviders: ListEmailOAuthProviders;
    startEmailOAuth: StartEmailOAuth;
  };
  sso: SsoApiPort;
  teams: {
    listTeams: ListTeams;
    getTeam: GetTeam;
    createTeam: CreateTeam;
    updateTeam: UpdateTeam;
    deleteTeam: DeleteTeam;
    listMembers: ListTeamMembers;
    addMembers: AddTeamMembers;
    removeMember: RemoveTeamMember;
  };
  identity: {
    getCurrentUser: GetCurrentUser;
    login: Login;
    logout: Logout;
    signup: Signup;
    verifyEmail: VerifyEmail;
    resendVerification: ResendVerification;
    forgotPassword: ForgotPassword;
    resetPassword: ResetPassword;
    updateProfile: UpdateProfile;
    changePassword: ChangePassword;
    listSessions: ListSessions;
    revokeSession: RevokeSession;
    revokeOtherSessions: RevokeOtherSessions;
  };
  tenancy: {
    listMyTenants: ListMyTenants;
    ensureActiveTenant: EnsureActiveTenant;
    switchTenant: SwitchTenant;
    createTenant: CreateTenant;
    getTenant: GetTenant;
    updateTenant: UpdateTenant;
    listMembers: ListMembers;
    changeRole: ChangeRole;
    removeMember: RemoveMember;
    resetMemberMfa: ResetMemberMfa;
    leaveTenant: LeaveTenant;
    listInvitations: ListInvitations;
    invite: Invite;
    resendInvitation: ResendInvitation;
    revokeInvitation: RevokeInvitation;
    openInvitation: OpenInvitation;
    acceptInvitation: AcceptInvitation;
    acceptInvitationNew: AcceptInvitationNew;
    forgetInvitation: ForgetInvitation;
    logoutForInvitation: LogoutForInvitation;
    getSetupStatus: GetSetupStatus;
    runSetup: RunSetup;
  };
}

/** Ports the container needs. Tests pass fakes for some of them; the rest use the HTTP adapters. */
export interface ContainerPorts {
  identityApi: IdentityApiPort;
  tenancyApi: TenancyApiPort;
  inboxesApi: InboxesApiPort;
  contactsApi: ContactsApiPort;
  conversationsApi: ConversationsApiPort;
  repliesApi: RepliesApiPort;
  assignmentsApi: AssignmentsApiPort;
  automationsApi: AutomationsApiPort;
  searchApi: SearchApiPort;
  reportsApi: ReportsApiPort;
  slaApi: SlaApiPort;
  rolesApi: RolesApiPort;
  appearanceApi: AppearanceApiPort;
  apiKeysApi: ApiKeysApiPort;
  auditApi: AuditApiPort;
  privacyApi: PrivacyApiPort;
  campaignsApi: CampaignsApiPort;
  dealsApi: DealsApiPort;
  catalogApi: CatalogApiPort;
  callsApi: CallsApiPort;
  flowsApi: FlowsApiPort;
  outgoingWebhooksApi: OutgoingWebhooksApiPort;
  csatApi: CsatApiPort;
  remindersApi: RemindersApiPort;
  attributesApi: AttributesApiPort;
  aiApi: AiApiPort;
  knowledgeApi: KnowledgeApiPort;
  notificationsApi: NotificationsApiPort;
  webhooksApi: WebhooksApiPort;
  webchatApi: WebchatApiPort;
  mfaApi: MfaApiPort;
  teamsApi: TeamsApiPort;
  ssoApi: SsoApiPort;
  invitationTokens: InvitationTokenStore;
}

export function createContainer(overrides: Partial<ContainerPorts> = {}): Container {
  const ports: ContainerPorts = {
    identityApi: overrides.identityApi ?? new HttpIdentityApiAdapter(),
    tenancyApi: overrides.tenancyApi ?? new HttpTenancyApiAdapter(),
    inboxesApi:
      overrides.inboxesApi ??
      lazyPort(() =>
        import('@/modules/inboxes/adapters/http-inboxes-api-adapter').then((m) => new m.HttpInboxesApiAdapter()),
      ),
    // Lazy since spec 0030 (ADR-0023 budget): contacts are read by the inbox and the contacts
    // page, both lazy pages.
    contactsApi:
      overrides.contactsApi ??
      lazyPort(() =>
        import('@/modules/contacts/adapters/http-contacts-api-adapter').then((m) => new m.HttpContactsApiAdapter()),
      ),
    conversationsApi:
      overrides.conversationsApi ??
      lazyPort(() =>
        import('@/modules/conversations/adapters/http-conversations-api-adapter').then(
          (m) => new m.HttpConversationsApiAdapter(),
        ),
      ),
    repliesApi:
      overrides.repliesApi ??
      lazyPort(() =>
        import('@/modules/replies/adapters/http-replies-api-adapter').then((m) => new m.HttpRepliesApiAdapter()),
      ),
    assignmentsApi:
      overrides.assignmentsApi ??
      lazyPort(() =>
        import('@/modules/assignments/adapters/http-assignments-api-adapter').then(
          (m) => new m.HttpAssignmentsApiAdapter(),
        ),
      ),
    automationsApi:
      overrides.automationsApi ??
      lazyPort(() =>
        import('@/modules/automations/adapters/http-automations-api-adapter').then(
          (m) => new m.HttpAutomationsApiAdapter(),
        ),
      ),
    searchApi:
      overrides.searchApi ??
      lazyPort(() =>
        import('@/modules/search/adapters/http-search-api-adapter').then((m) => new m.HttpSearchApiAdapter()),
      ),
    reportsApi:
      overrides.reportsApi ??
      lazyPort(() =>
        import('@/modules/reports/adapters/http-reports-api-adapter').then((m) => new m.HttpReportsApiAdapter()),
      ),
    slaApi:
      overrides.slaApi ??
      lazyPort(() => import('@/modules/sla/adapters/http-sla-api-adapter').then((m) => new m.HttpSlaApiAdapter())),
    rolesApi:
      overrides.rolesApi ??
      lazyPort(() =>
        import('@/modules/tenancy/adapters/http-roles-api-adapter').then((m) => new m.HttpRolesApiAdapter()),
      ),
    appearanceApi:
      overrides.appearanceApi ??
      lazyPort(() =>
        import('@/modules/tenancy/adapters/http-appearance-api-adapter').then((m) => new m.HttpAppearanceApiAdapter()),
      ),
    apiKeysApi:
      overrides.apiKeysApi ??
      lazyPort(() =>
        import('@/modules/apikeys/adapters/http-apikeys-api-adapter').then((m) => new m.HttpApiKeysApiAdapter()),
      ),
    auditApi:
      overrides.auditApi ??
      lazyPort(() =>
        import('@/modules/audit/adapters/http-audit-api-adapter').then((m) => new m.HttpAuditApiAdapter()),
      ),
    privacyApi:
      overrides.privacyApi ??
      lazyPort(() =>
        import('@/modules/privacy/adapters/http-privacy-api-adapter').then((m) => new m.HttpPrivacyApiAdapter()),
      ),
    campaignsApi:
      overrides.campaignsApi ??
      lazyPort(() =>
        import('@/modules/campaigns/adapters/http-campaigns-api-adapter').then((m) => new m.HttpCampaignsApiAdapter()),
      ),
    dealsApi:
      overrides.dealsApi ??
      lazyPort(() =>
        import('@/modules/deals/adapters/http-deals-api-adapter').then((m) => new m.HttpDealsApiAdapter()),
      ),
    catalogApi:
      overrides.catalogApi ??
      lazyPort(() =>
        import('@/modules/catalog/adapters/http-catalog-api-adapter').then((m) => new m.HttpCatalogApiAdapter()),
      ),
    callsApi:
      overrides.callsApi ??
      lazyPort(() =>
        import('@/modules/calls/adapters/http-calls-api-adapter').then((m) => new m.HttpCallsApiAdapter()),
      ),
    flowsApi:
      overrides.flowsApi ??
      lazyPort(() =>
        import('@/modules/flows/adapters/http-flows-api-adapter').then((m) => new m.HttpFlowsApiAdapter()),
      ),
    outgoingWebhooksApi:
      overrides.outgoingWebhooksApi ??
      lazyPort(() =>
        import('@/modules/apikeys/adapters/http-webhooks-api-adapter').then(
          (m) => new m.HttpOutgoingWebhooksApiAdapter(),
        ),
      ),
    csatApi:
      overrides.csatApi ??
      lazyPort(() => import('@/modules/csat/adapters/http-csat-api-adapter').then((m) => new m.HttpCsatApiAdapter())),
    remindersApi:
      overrides.remindersApi ??
      lazyPort(() =>
        import('@/modules/reminders/adapters/http-reminders-api-adapter').then((m) => new m.HttpRemindersApiAdapter()),
      ),
    aiApi:
      overrides.aiApi ??
      lazyPort(() => import('@/modules/ai/adapters/http-ai-api-adapter').then((m) => new m.HttpAiApiAdapter())),
    knowledgeApi:
      overrides.knowledgeApi ??
      lazyPort(() =>
        import('@/modules/knowledge/adapters/http-knowledge-api-adapter').then((m) => new m.HttpKnowledgeApiAdapter()),
      ),
    attributesApi:
      overrides.attributesApi ??
      lazyPort(() =>
        import('@/modules/attributes/adapters/http-attributes-api-adapter').then(
          (m) => new m.HttpAttributesApiAdapter(),
        ),
      ),
    notificationsApi:
      overrides.notificationsApi ??
      lazyPort(() =>
        import('@/modules/notifications/adapters/http-notifications-api-adapter').then(
          (m) => new m.HttpNotificationsApiAdapter(),
        ),
      ),
    webhooksApi:
      overrides.webhooksApi ??
      lazyPort(() =>
        import('@/modules/inboxes/adapters/http-webhooks-api-adapter').then((m) => new m.HttpWebhooksApiAdapter()),
      ),
    webchatApi:
      overrides.webchatApi ??
      lazyPort(() =>
        import('@/modules/inboxes/adapters/http-webchat-api-adapter').then((m) => new m.HttpWebchatApiAdapter()),
      ),
    teamsApi:
      overrides.teamsApi ??
      lazyPort(() =>
        import('@/modules/teams/adapters/http-teams-api-adapter').then((m) => new m.HttpTeamsApiAdapter()),
      ),
    mfaApi:
      overrides.mfaApi ??
      lazyPort(() => import('@/modules/identity/adapters/http-mfa-api-adapter').then((m) => new m.HttpMfaApiAdapter())),
    ssoApi: overrides.ssoApi ?? new HttpSsoApiAdapter(),
    invitationTokens: overrides.invitationTokens ?? new SessionStorageTokenStore(),
  };
  // With the real HTTP adapters, a 403 sso_required sends the browser to the company's sign-in.
  if (!overrides.ssoApi) installSsoRequiredRedirect();
  // A 403 mfa_enrollment_required sends the person to set two-step sign-in up (spec 0036).
  if (!overrides.identityApi) installMfaRequiredRedirect();
  // tenancy reaches the session through this port, built from identity's use cases, so neither
  // module imports the other (spec 0004 plan §7).
  const getCurrentUser = createGetCurrentUser(ports.identityApi);
  const logout = createLogout(ports.identityApi);
  const session: SessionPort = {
    hasSession: async () => (await getCurrentUser()) !== null,
    logout: () => logout(),
  };
  const api = ports.tenancyApi;
  const inboxes = ports.inboxesApi;
  const contacts = ports.contactsApi;
  const teams = ports.teamsApi;
  const tokens = ports.invitationTokens;
  return {
    conversations: ports.conversationsApi,
    mfa: ports.mfaApi,
    replies: ports.repliesApi,
    assignments: ports.assignmentsApi,
    automations: ports.automationsApi,
    search: ports.searchApi,
    reports: ports.reportsApi,
    sla: ports.slaApi,
    roles: ports.rolesApi,
    appearance: ports.appearanceApi,
    apiKeys: ports.apiKeysApi,
    audit: ports.auditApi,
    privacy: ports.privacyApi,
    campaigns: ports.campaignsApi,
    deals: ports.dealsApi,
    catalog: ports.catalogApi,
    calls: ports.callsApi,
    flows: ports.flowsApi,
    outgoingWebhooks: ports.outgoingWebhooksApi,
    csat: ports.csatApi,
    reminders: ports.remindersApi,
    attributes: ports.attributesApi,
    ai: ports.aiApi,
    knowledge: ports.knowledgeApi,
    notifications: ports.notificationsApi,
    webhooks: ports.webhooksApi,
    webchat: ports.webchatApi,
    sso: ports.ssoApi,
    contacts: {
      list: createListContacts(contacts),
      get: createGetContact(contacts),
      create: createCreateContact(contacts),
      update: createUpdateContact(contacts),
      block: createBlockContact(contacts),
      unblock: createUnblockContact(contacts),
      delete: createDeleteContact(contacts),
      restore: createRestoreContact(contacts),
      erase: createEraseContact(contacts),
      listNotes: createListNotes(contacts),
      addNote: createAddNote(contacts),
      editNote: createEditNote(contacts),
      deleteNote: createDeleteNote(contacts),
      listHistory: createListHistory(contacts),
      // The port is lazy: reading a method loads nothing until it is called.
      previewMerge: contacts.previewMerge,
      merge: contacts.merge,
      listMerges: contacts.listMerges,
      undoMerge: contacts.undoMerge,
      listDuplicates: contacts.listDuplicates,
      contactDuplicates: contacts.contactDuplicates,
      dismissDuplicate: contacts.dismissDuplicate,
      getSettings: contacts.getSettings,
      saveSettings: contacts.saveSettings,
      listMemories: contacts.listMemories,
      addMemory: contacts.addMemory,
      editMemory: contacts.editMemory,
      deleteMemory: contacts.deleteMemory,
    },
    inboxes: {
      listProviders: createListProviders(inboxes),
      listInboxes: createListInboxes(inboxes),
      getInbox: createGetInbox(inboxes),
      createInbox: createCreateInbox(inboxes),
      updateInbox: createUpdateInbox(inboxes),
      listMembers: createListInboxMembers(inboxes),
      addMembers: createAddInboxMembers(inboxes),
      removeMember: createRemoveInboxMember(inboxes),
      updateMember: createUpdateInboxMember(inboxes),
      disconnect: createDisconnectInbox(inboxes),
      reconnect: createReconnectInbox(inboxes),
      replaceCredentials: createReplaceInboxCredentials(inboxes),
      registerWebhook: createRegisterInboxWebhook(inboxes),
      archive: createArchiveInbox(inboxes),
      listEmailOAuthProviders: createListEmailOAuthProviders(inboxes),
      startEmailOAuth: createStartEmailOAuth(inboxes),
    },
    teams: {
      listTeams: createListTeams(teams),
      getTeam: createGetTeam(teams),
      createTeam: createCreateTeam(teams),
      updateTeam: createUpdateTeam(teams),
      deleteTeam: createDeleteTeam(teams),
      listMembers: createListTeamMembers(teams),
      addMembers: createAddTeamMembers(teams),
      removeMember: createRemoveTeamMember(teams),
    },
    identity: {
      getCurrentUser,
      login: createLogin(ports.identityApi),
      logout,
      signup: createSignup(ports.identityApi),
      verifyEmail: createVerifyEmail(ports.identityApi),
      resendVerification: createResendVerification(ports.identityApi),
      forgotPassword: createForgotPassword(ports.identityApi),
      resetPassword: createResetPassword(ports.identityApi),
      updateProfile: createUpdateProfile(ports.identityApi),
      changePassword: createChangePassword(ports.identityApi),
      listSessions: createListSessions(ports.identityApi),
      revokeSession: createRevokeSession(ports.identityApi),
      revokeOtherSessions: createRevokeOtherSessions(ports.identityApi),
    },
    tenancy: {
      listMyTenants: createListMyTenants(api),
      ensureActiveTenant: createEnsureActiveTenant(api),
      switchTenant: createSwitchTenant(api),
      createTenant: createCreateTenant(api),
      getTenant: createGetTenant(api),
      updateTenant: createUpdateTenant(api),
      listMembers: createListMembers(api),
      changeRole: createChangeRole(api),
      removeMember: createRemoveMember(api),
      resetMemberMfa: createResetMemberMfa(api),
      leaveTenant: createLeaveTenant(api),
      listInvitations: createListInvitations(api),
      invite: createInvite(api),
      resendInvitation: createResendInvitation(api),
      revokeInvitation: createRevokeInvitation(api),
      openInvitation: createOpenInvitation(api, session, tokens),
      acceptInvitation: createAcceptInvitation(api, tokens),
      acceptInvitationNew: createAcceptInvitationNew(api, tokens),
      forgetInvitation: createForgetInvitation(tokens),
      logoutForInvitation: createLogoutForInvitation(session),
      getSetupStatus: createGetSetupStatus(api),
      runSetup: createRunSetup(api),
    },
  };
}
