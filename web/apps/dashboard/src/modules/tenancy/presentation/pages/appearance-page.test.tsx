import { getGetMeMockHandler } from '@omni/api-client/msw';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { renderApp } from '@/test/render-app';

const ME = {
  id: '0193a6a4-0000-7000-8000-000000000001',
  email: 'ana@example.com',
  display_name: 'Ana',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
};
const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const LOOK = { primary_color: null, radius: 'medium', font_size: 'normal', version: 1 };

function as(role: 'admin' | 'agent') {
  return [
    getGetMeMockHandler(ME),
    http.get('*/api/v1/me/tenants', () =>
      HttpResponse.json({ items: [{ id: ACME, name: 'Acme', role, last_used_at: null }], active_tenant_id: ACME }),
    ),
  ];
}

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => {
  server.resetHandlers();
  localStorage.clear();
  document.getElementById('omni-company-theme')?.remove();
});
afterAll(() => server.close());

describe('/settings/appearance (spec 0057)', () => {
  it('previews a colour, saves it and the panel wears it', async () => {
    let saved: unknown;
    let current: Record<string, unknown> = LOOK;
    server.use(
      ...as('admin'),
      http.get('*/api/v1/tenant/appearance', () => HttpResponse.json(current)),
      http.put('*/api/v1/tenant/appearance', async ({ request }) => {
        saved = await request.json();
        current = { primary_color: '#0f8a7e', radius: 'round', font_size: 'normal', version: 2 };
        return HttpResponse.json(current);
      }),
    );
    const user = userEvent.setup();
    renderApp('/settings/appearance');
    expect(await screen.findByRole('heading', { level: 1, name: 'Apariencia' })).toBeInTheDocument();

    await user.click(await screen.findByRole('button', { name: 'Usar #0f8a7e' }));
    expect(screen.getByRole('textbox', { name: 'Código del color' })).toHaveValue('#0f8a7e');
    const preview = screen.getByRole('group', { name: 'Vista previa' });
    expect(preview.style.getPropertyValue('--primary')).toBe('#0f8a7e');
    // Nothing is worn until it is saved.
    expect(document.getElementById('omni-company-theme')).toBeNull();

    await user.click(screen.getByRole('combobox', { name: 'Redondeo' }));
    await user.click(await screen.findByRole('option', { name: 'Redondo' }));
    await user.click(screen.getByRole('button', { name: 'Guardar apariencia' }));

    await waitFor(() =>
      expect(saved).toEqual({ primary_color: '#0f8a7e', radius: 'round', font_size: 'normal', version: 1 }),
    );
    expect(await screen.findByText('Guardado. Todas las personas de la empresa ven el cambio.')).toBeInTheDocument();
    await waitFor(() =>
      expect(document.getElementById('omni-company-theme')?.textContent).toContain('--primary:#0f8a7e'),
    );
    expect(localStorage.getItem('omni.appearance')).toContain('--radius:1rem');
  });

  it('refuses a colour it cannot read and goes back to Omni', async () => {
    server.use(
      ...as('admin'),
      http.get('*/api/v1/tenant/appearance', () =>
        HttpResponse.json({ ...LOOK, primary_color: '#c2416b', version: 3 }),
      ),
    );
    const user = userEvent.setup();
    renderApp('/settings/appearance');
    const hex = await screen.findByRole('textbox', { name: 'Código del color' });
    await user.clear(hex);
    await user.type(hex, 'rojo');
    expect(screen.getByText('Escribe un color como #6e62cd.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Guardar apariencia' })).toBeDisabled();

    await user.click(screen.getByRole('button', { name: 'Volver al tema de Omni' }));
    expect(hex).toHaveValue('');
    expect(
      within(screen.getByRole('group', { name: 'Vista previa' })).getByText('Botón principal'),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Color de Omni' })).toHaveAttribute('aria-pressed', 'true');
  });

  it('is for admins: an agent has no entry and sees it is theirs to change', async () => {
    server.use(
      ...as('agent'),
      http.get('*/api/v1/tenant/appearance', () => HttpResponse.json(LOOK)),
    );
    renderApp('/settings/appearance');
    expect(await screen.findByRole('heading', { level: 1, name: 'Apariencia' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Guardar apariencia' })).not.toBeInTheDocument();
    const nav = screen.getByRole('navigation', { name: 'Principal' });
    expect(within(nav).queryByRole('link', { name: 'Apariencia' })).not.toBeInTheDocument();
  });
});
