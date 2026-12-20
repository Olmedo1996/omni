import { describe, expect, it } from 'vitest';

import { isOwnSignInUrl, issuerFieldsOf, type Settings, ssoOnlyBlockers } from './sso';

describe('isOwnSignInUrl', () => {
  it('accepts only our own sign-in addresses', () => {
    expect(isOwnSignInUrl('/api/v1/auth/sso/start?tenant_id=a&provider_id=b')).toBe(true);
    expect(isOwnSignInUrl('/login/sso/0193a6a4-0000-7000-8000-00000000ac00')).toBe(true);
    for (const bad of [
      'https://evil.example/api/v1/auth/sso/start?x',
      '//evil.example/login/sso/0193a6a4-0000-7000-8000-00000000ac00',
      'javascript:alert(1)',
      '/login/sso/0193a6a4-0000-7000-8000-00000000ac00/../../x',
      '/api/v1/auth/sso/callback?state=x',
    ]) {
      expect(isOwnSignInUrl(bad), bad).toBe(false);
    }
  });
});

describe('issuerFieldsOf', () => {
  it('asks each template for what builds its issuer', () => {
    expect(issuerFieldsOf('google_workspace')).toEqual([]);
    expect(issuerFieldsOf('entra_id')).toEqual(['directoryId']);
    expect(issuerFieldsOf('keycloak')).toEqual(['baseUrl', 'realm']);
    expect(issuerFieldsOf('okta')).toEqual(['baseUrl']);
    expect(issuerFieldsOf('oidc')).toEqual(['issuer']);
  });
});

describe('ssoOnlyBlockers', () => {
  const base: Settings = {
    passwordLoginEnabled: true,
    ssoOnly: false,
    ssoAppliesToAdmins: false,
    sessionMaxHours: 12,
    autoProvision: true,
    defaultRole: 'agent',
    roleMapping: [],
    requireGroup: false,
    mfaRequired: false,
    membersWithoutMfa: 0,
    canRequireMfa: true,
    version: 1,
    activeProviders: 1,
    verifiedDomains: 1,
    sessionIsSso: true,
  };

  it('is empty when a provider, a domain and an SSO session are there', () => {
    expect(ssoOnlyBlockers(base)).toEqual([]);
  });

  it('names what is missing, in order', () => {
    expect(ssoOnlyBlockers({ ...base, activeProviders: 0, verifiedDomains: 0, sessionIsSso: false })).toEqual([
      'provider',
      'domain',
      'session',
    ]);
  });
});
