import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { renderApp } from '@/test/render-app';

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000001',
  email: 'ana@acme.test',
  display_name: 'Ana',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const KC = '0193a6a4-0000-7000-8000-0000000000c1';
const START = `/api/v1/auth/sso/start?provider_id=${KC}`;

const acmeLogin = {
  tenant_id: ACME,
  tenant_name: 'Acme',
  providers: [{ provider_id: KC, display_name: 'Acme SSO', kind: 'keycloak', start_url: START }],
  password_allowed: true,
};

const provider = (over: Record<string, unknown> = {}) => ({
  id: KC,
  kind: 'keycloak',
  display_name: 'Acme SSO',
  issuer: 'https://sso.acme.test/realms/acme',
  client_id: 'omni',
  secret_set: true,
  secret_updated_at: '2026-12-14T10:00:00Z',
  scopes: ['openid', 'email', 'profile'],
  groups_claim: '',
  hosted_domain: '',
  status: 'draft',
  linked_count: 0,
  version: 1,
  created_at: '2026-12-14T10:00:00Z',
  updated_at: '2026-12-14T10:00:00Z',
  ...over,
});

const settings = {
  password_login_enabled: true,
  sso_only: false,
  sso_applies_to_admins: false,
  session_max_hours: 12,
  auto_provision: false,
  default_role: 'agent',
  role_mapping: [],
  require_group: false,
  mfa_required: false,
  members_without_mfa: 2,
  can_require_mfa: false,
  version: 1,
  active_providers: 0,
  verified_domains: 0,
  session_is_sso: false,
  redirect_url: 'http://localhost:8080/api/v1/auth/sso/callback',
};

function problem(status: number, code: string) {
  return HttpResponse.json(
    { type: 'about:blank', title: 'x', status, code, instance: '/x', request_id: 'r' },
    { status, headers: { 'Content-Type': 'application/problem+json' } },
  );
}

function signedOut() {
  return [http.get('*/api/v1/me', () => problem(401, 'unauthorized'))];
}

function as(role: 'admin' | 'supervisor' | 'agent') {
  return [
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({ items: [{ id: ACME, name: 'Acme', role, last_used_at: null }], active_tenant_id: ACME }),
    ),
  ];
}

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('/login/sso', () => {
  it('finds the company of a work email and shows its providers', async () => {
    const asked: unknown[] = [];
    server.use(
      ...signedOut(),
      http.post('*/api/v1/auth/sso/discover', async ({ request }) => {
        asked.push(await request.json());
        return HttpResponse.json(acmeLogin);
      }),
    );
    const user = userEvent.setup();
    renderApp('/login/sso');
    await user.type(await screen.findByLabelText('Email de trabajo'), 'ana@acme.test');
    await user.click(screen.getByRole('button', { name: 'Continuar' }));
    const button = await screen.findByRole('link', { name: 'Continuar con Acme SSO' });
    expect(button).toHaveAttribute('href', START);
    expect(asked).toEqual([{ email: 'ana@acme.test' }]);
    expect(screen.getByRole('heading', { name: 'Acme' })).toBeInTheDocument();
  });

  it('says so when the email has no single sign-on', async () => {
    server.use(
      ...signedOut(),
      http.post('*/api/v1/auth/sso/discover', () => HttpResponse.json({ providers: [], password_allowed: true })),
    );
    const user = userEvent.setup();
    renderApp('/login/sso?email=eva%40gmail.com');
    expect(await screen.findByLabelText('Email de trabajo')).toHaveValue('eva@gmail.com');
    await user.click(screen.getByRole('button', { name: 'Continuar' }));
    expect(
      await screen.findByText('No encontramos un inicio de sesión con SSO para ese email. Entra con tu contraseña.'),
    ).toBeInTheDocument();
  });

  it('opens the direct link of a company', async () => {
    server.use(
      ...signedOut(),
      http.get(`*/api/v1/auth/sso/tenants/${ACME}`, () => HttpResponse.json(acmeLogin)),
    );
    renderApp(`/login/sso/${ACME}`);
    expect(await screen.findByRole('link', { name: 'Continuar con Acme SSO' })).toHaveAttribute('href', START);
  });
});

describe('/login after a failed company sign-in', () => {
  it('shows the reason the provider sign-in did not work', async () => {
    server.use(...signedOut());
    renderApp('/login?error=not_provisioned');
    expect(await screen.findByRole('alert')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Entrar con SSO' })).toBeInTheDocument();
  });
});

describe('/settings/security/sign-in', () => {
  it('admins see the providers and add a domain', async () => {
    const added: unknown[] = [];
    let domains: unknown[] = [];
    server.use(
      ...as('admin'),
      http.get('*/api/v1/tenant/auth-settings', () => HttpResponse.json(settings)),
      http.get('*/api/v1/tenant/auth-providers', () =>
        HttpResponse.json({ items: [provider()], redirect_url: settings.redirect_url }),
      ),
      http.get('*/api/v1/tenant/auth-domains', () => HttpResponse.json({ items: domains })),
      http.post('*/api/v1/tenant/auth-domains', async ({ request }) => {
        added.push(await request.json());
        const d = {
          id: '0193a6a4-0000-7000-8000-0000000000d1',
          domain: 'acme.test',
          txt_name: '_omni-verify.acme.test',
          txt_value: 'omni-verify=abc',
          verified: false,
          created_at: '2026-12-14T10:00:00Z',
        };
        domains = [d];
        return HttpResponse.json(d, { status: 201 });
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/security/sign-in');
    const table = await screen.findByRole('table', { name: 'Proveedores' });
    expect(within(table).getByText('Acme SSO')).toBeInTheDocument();
    expect(within(table).getByText('Keycloak')).toBeInTheDocument();
    expect(screen.getByLabelText('URL de redirección')).toHaveValue(settings.redirect_url);
    // Two-step requirement (spec 0036): the count shows, and the box waits for the admin's own.
    expect(screen.getByText('2 miembros todavía no la tienen.')).toBeInTheDocument();
    expect(screen.getByLabelText('Exigir verificación en dos pasos')).toBeDisabled();
    expect(screen.getByText('Activa primero tu propia verificación en dos pasos en tu perfil.')).toBeInTheDocument();

    await user.type(screen.getByLabelText('Dominio'), 'acme.test');
    await user.click(screen.getByRole('button', { name: 'Añadir dominio' }));
    await waitFor(() => expect(added).toEqual([{ domain: 'acme.test' }]));
    expect(await screen.findByText('omni-verify=abc')).toBeInTheDocument();
  });

  it('shows the result of a test sign-in', async () => {
    server.use(
      ...as('admin'),
      http.get('*/api/v1/tenant/auth-settings', () => HttpResponse.json(settings)),
      http.get('*/api/v1/tenant/auth-providers', () =>
        HttpResponse.json({ items: [provider({ tested_at: '2026-12-14T11:00:00Z' })], redirect_url: '' }),
      ),
      http.get('*/api/v1/tenant/auth-domains', () => HttpResponse.json({ items: [] })),
    );
    renderApp('/settings/security/sign-in?tested=1');
    expect(
      await screen.findByText('La prueba funcionó: el proveedor quedó probado y ya puedes activarlo.'),
    ).toBeInTheDocument();
  });

  it('agents only read that an admin manages it', async () => {
    server.use(...as('agent'));
    renderApp('/settings/security/sign-in');
    expect(
      await screen.findByText('Solo un administrador puede cambiar cómo se inicia sesión en la empresa.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });
});

describe('/settings/profile', () => {
  it('offers to link the account to the company provider', async () => {
    server.use(
      ...as('agent'),
      http.get('*/api/v1/me/sso-links', () =>
        HttpResponse.json({ items: [{ provider_id: KC, display_name: 'Acme SSO', kind: 'keycloak', linked: false }] }),
      ),
    );
    renderApp('/settings/profile?sso_linked=1');
    expect(await screen.findByText('Inicio de sesión con la empresa')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Vincular/ })).toBeInTheDocument();
    expect(screen.getByText('Tu cuenta quedó vinculada.')).toBeInTheDocument();
  });
});
