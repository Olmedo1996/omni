import { customFetch } from '@omni/api-client/custom-fetch';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { UnauthenticatedError } from '@/shared/http/api-error';

import { SsoRuleError, ValidationError, VersionConflictError } from '../domain/errors';
import { HttpSsoApiAdapter } from './http-sso-api-adapter';
import { installSsoRequiredRedirect } from './sso-required';

const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const P1 = '0193a6a4-0000-7000-8000-0000000000a1';

const provider = (over: Record<string, unknown> = {}) => ({
  id: P1,
  kind: 'keycloak',
  display_name: 'Acme SSO',
  issuer: 'https://sso.acme.test/realms/acme',
  client_id: 'omni',
  secret_set: true,
  secret_updated_at: '2026-12-14T10:00:00Z',
  scopes: ['openid', 'email', 'profile'],
  groups_claim: 'groups',
  hosted_domain: '',
  status: 'draft',
  linked_count: 0,
  version: 3,
  created_at: '2026-12-14T10:00:00Z',
  updated_at: '2026-12-14T10:00:00Z',
  ...over,
});

function problem(status: number, code: string, extra: Record<string, unknown> = {}) {
  return HttpResponse.json(
    { type: 'about:blank', title: 'x', status, code, instance: '/x', request_id: 'r', ...extra },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  );
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('HttpSsoApiAdapter', () => {
  const api = new HttpSsoApiAdapter();

  it('reads the providers of a company found by email', async () => {
    let sent: unknown;
    server.use(
      http.post('*/api/v1/auth/sso/discover', async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json({
          tenant_id: ACME,
          tenant_name: 'Acme',
          password_allowed: false,
          providers: [
            { provider_id: P1, display_name: 'Acme SSO', kind: 'keycloak', start_url: '/api/v1/auth/sso/start?x=1' },
          ],
        });
      }),
    );
    await expect(api.discover('ana@acme.test')).resolves.toEqual({
      tenantId: ACME,
      tenantName: 'Acme',
      passwordAllowed: false,
      providers: [
        { providerId: P1, displayName: 'Acme SSO', kind: 'keycloak', startUrl: '/api/v1/auth/sso/start?x=1' },
      ],
    });
    expect(sent).toEqual({ email: 'ana@acme.test' });
  });

  it('builds the issuer of the template and never sends an empty secret on edit', async () => {
    const bodies: unknown[] = [];
    const matches: (string | null)[] = [];
    server.use(
      http.post('*/api/v1/tenant/auth-providers', async ({ request }) => {
        bodies.push(await request.json());
        return HttpResponse.json(provider(), { status: 201 });
      }),
      http.patch(`*/api/v1/tenant/auth-providers/${P1}`, async ({ request }) => {
        bodies.push(await request.json());
        matches.push(request.headers.get('If-Match'));
        return HttpResponse.json(provider({ version: 4 }));
      }),
    );
    await api.createProvider({
      kind: 'keycloak',
      displayName: 'Acme SSO',
      issuer: { baseUrl: ' https://sso.acme.test ', realm: 'acme', issuer: '', directoryId: '' },
      clientId: 'omni',
      clientSecret: 's3cret',
      groupsClaim: 'groups',
      hostedDomain: '',
    });
    const saved = await api.updateProvider(P1, { displayName: 'Acme', clientSecret: '' }, 3);
    expect(bodies).toEqual([
      {
        kind: 'keycloak',
        display_name: 'Acme SSO',
        issuer: { base_url: 'https://sso.acme.test', realm: 'acme' },
        client_id: 'omni',
        client_secret: 's3cret',
        groups_claim: 'groups',
      },
      { display_name: 'Acme' },
    ]);
    expect(matches).toEqual(['"3"']);
    expect(saved.version).toBe(4);
  });

  it('turns problems into domain errors', async () => {
    server.use(
      http.delete(`*/api/v1/tenant/auth-providers/${P1}`, () => problem(409, 'provider_in_use')),
      http.put('*/api/v1/tenant/auth-settings', () => problem(409, 'version_conflict')),
      http.post('*/api/v1/tenant/auth-domains', () =>
        problem(422, 'validation_failed', { errors: [{ field: 'domain', code: 'invalid' }] }),
      ),
      http.get('*/api/v1/tenant/auth-domains', () => problem(401, 'unauthorized')),
    );
    await expect(api.deleteProvider(P1, 1)).rejects.toEqual(new SsoRuleError('provider_in_use'));
    await expect(
      api.updateSettings(
        {
          passwordLoginEnabled: true,
          ssoOnly: false,
          ssoAppliesToAdmins: false,
          sessionMaxHours: 12,
          autoProvision: true,
          defaultRole: 'agent',
          roleMapping: [],
          requireGroup: false,
          mfaRequired: false,
        },
        1,
      ),
    ).rejects.toBeInstanceOf(VersionConflictError);
    await expect(api.addDomain('x')).rejects.toBeInstanceOf(ValidationError);
    await expect(api.listDomains()).rejects.toBeInstanceOf(UnauthenticatedError);
  });
});

describe('installSsoRequiredRedirect', () => {
  it('goes once to the company sign-in page of a 403 sso_required, and nowhere else', async () => {
    const went: string[] = [];
    installSsoRequiredRedirect((u) => went.push(u));
    server.use(
      http.get('*/api/v1/x', () => problem(403, 'sso_required', { meta: { start_url: `/login/sso/${ACME}` } })),
      http.get('*/api/v1/y', () => problem(403, 'sso_required', { meta: { start_url: 'https://evil.example' } })),
    );
    await customFetch('/api/v1/x');
    await customFetch('/api/v1/x');
    expect(went).toEqual([`/login/sso/${ACME}`]);

    installSsoRequiredRedirect((u) => went.push(u));
    await customFetch('/api/v1/y');
    expect(went).toEqual([`/login/sso/${ACME}`]);
  });
});
