// What the company sign-in screens work with (spec 0022). Plain data: no framework, no HTTP.

export type ProviderKind = 'google_workspace' | 'entra_id' | 'keycloak' | 'okta' | 'oidc';
export type ProviderStatus = 'draft' | 'active' | 'disabled';
export type SsoRole = 'admin' | 'supervisor' | 'agent';

export const PROVIDER_KINDS: readonly ProviderKind[] = ['google_workspace', 'entra_id', 'keycloak', 'okta', 'oidc'];
export const SSO_ROLES: readonly SsoRole[] = ['admin', 'supervisor', 'agent'];

/** Limits the backend enforces; the forms check them first to save the round trip. */
export const MAX_DISPLAY_NAME = 60;
export const MAX_SESSION_HOURS = 72;

/** One provider offered on a company's login page. */
export interface LoginOption {
  providerId: string;
  displayName: string;
  kind: ProviderKind;
  /** Relative URL the browser opens to sign in with it. */
  startUrl: string;
}

/** The sign-in options of a company, or of the company of an email domain. */
export interface TenantLogin {
  tenantId?: string;
  tenantName?: string;
  providers: LoginOption[];
  passwordAllowed: boolean;
}

/** What each template needs to build the issuer (spec 0022 §5.2). */
export interface IssuerFields {
  issuer?: string;
  directoryId?: string;
  baseUrl?: string;
  realm?: string;
}

export interface Provider {
  id: string;
  kind: ProviderKind;
  displayName: string;
  issuer: string;
  clientId: string;
  secretSet: boolean;
  groupsClaim: string;
  hostedDomain: string;
  status: ProviderStatus;
  testedAt?: Date;
  linkedCount: number;
  version: number;
}

export interface ProviderFields {
  kind: ProviderKind;
  displayName: string;
  issuer: IssuerFields;
  clientId: string;
  /** Empty when editing keeps the stored secret. */
  clientSecret: string;
  groupsClaim: string;
  hostedDomain: string;
}

export interface ProviderList {
  providers: Provider[];
  /** The URL to register in the provider as the redirect (callback) URL. */
  redirectUrl: string;
}

export interface ProviderCheck {
  issuer: string;
  authorizationEndpoint: string;
  tokenEndpoint: string;
  keyCount: number;
  supportsPkce: boolean;
}

export interface Domain {
  id: string;
  domain: string;
  txtName: string;
  txtValue: string;
  verified: boolean;
}

export interface RoleRule {
  group: string;
  role: SsoRole;
}

export interface SettingsFields {
  passwordLoginEnabled: boolean;
  ssoOnly: boolean;
  ssoAppliesToAdmins: boolean;
  sessionMaxHours: number;
  autoProvision: boolean;
  defaultRole: SsoRole;
  roleMapping: RoleRule[];
  requireGroup: boolean;
  /** People who sign in with a password must use two-step sign-in (spec 0036). */
  mfaRequired: boolean;
}

export interface Settings extends SettingsFields {
  version: number;
  activeProviders: number;
  verifiedDomains: number;
  /** Whether this admin's session was opened by a provider of this company. */
  sessionIsSso: boolean;
  /** Members still without two-step sign-in. */
  membersWithoutMfa: number;
  /** Whether this admin may turn the requirement on (their own two-step sign-in, or an SSO session). */
  canRequireMfa: boolean;
}

/** A provider of the person's company and whether their account is linked to it. */
export interface MyLink {
  providerId: string;
  displayName: string;
  kind: ProviderKind;
  linked: boolean;
}

/** Which issuer fields a template asks for. */
export function issuerFieldsOf(kind: ProviderKind): (keyof IssuerFields)[] {
  switch (kind) {
    case 'google_workspace':
      return [];
    case 'entra_id':
      return ['directoryId'];
    case 'keycloak':
      return ['baseUrl', 'realm'];
    case 'okta':
      return ['baseUrl'];
    case 'oidc':
      return ['issuer'];
  }
}

/**
 * Whether a URL the API gave is one of our own sign-in addresses, so the browser may open it.
 * Anything else (another host, a scheme) is ignored: it must not become an open redirect.
 */
export function isOwnSignInUrl(url: string): boolean {
  return /^\/(api\/v1\/auth\/sso\/start\?|login\/sso\/[0-9a-f-]{36}$)/.test(url);
}

/**
 * Turning on "SSO only" needs an active tested provider, a verified domain and a session
 * opened by the company's provider (spec 0022 §5.5). The reasons that are missing, in order.
 */
export function ssoOnlyBlockers(s: Settings): ('provider' | 'domain' | 'session')[] {
  return [
    ...(s.activeProviders === 0 ? (['provider'] as const) : []),
    ...(s.verifiedDomains === 0 ? (['domain'] as const) : []),
    ...(s.sessionIsSso ? [] : (['session'] as const)),
  ];
}
