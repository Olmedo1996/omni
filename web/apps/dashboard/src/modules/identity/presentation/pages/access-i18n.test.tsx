// The access pages in both languages (spec 0006 §12).
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it } from 'vitest';

import { setLocale } from '@/shared/i18n';
import { renderApp } from '@/test/render-app';

const server = setupServer();
beforeAll(() => server.listen({ onUnhandledFrame: 'error' }));
beforeEach(() => server.use(http.get('*/api/v1/me', () => new HttpResponse(null, { status: 401 }))));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe('/login', () => {
  it('changes language without losing what was typed, errors included', async () => {
    renderApp('/login');
    const user = userEvent.setup();
    await user.type(await screen.findByLabelText('Email'), 'ana@example.com');
    await user.click(screen.getByRole('button', { name: 'Entrar' }));
    expect(await screen.findByText('Escribe tu contraseña.')).toBeInTheDocument();
    expect(document.title).toBe('Iniciar sesión · omni');

    await user.click(screen.getByRole('button', { name: 'Idioma' }));
    await user.click(await screen.findByRole('menuitemradio', { name: 'English' }));

    expect(await screen.findByRole('heading', { name: 'Log in' })).toBeInTheDocument();
    expect(screen.getByText('Enter your password.')).toBeInTheDocument();
    expect(screen.getByLabelText('Email')).toHaveValue('ana@example.com');
    await waitFor(() => expect(document.title).toBe('Log in · omni'));
  });
});

describe('sign-up in English', () => {
  it('shows the whole journey in English and tells the backend', async () => {
    let language: string | null = null;
    server.use(
      http.post('*/api/v1/auth/signup', ({ request }) => {
        language = request.headers.get('Accept-Language');
        return HttpResponse.json({ status: 'accepted' }, { status: 202 });
      }),
    );
    await setLocale('en');
    renderApp('/signup');
    const user = userEvent.setup();
    expect(await screen.findByRole('heading', { name: 'Create an account' })).toBeInTheDocument();
    expect(screen.getByText('At least 10 characters. Avoid common passwords.')).toBeInTheDocument();
    await user.type(screen.getByLabelText('Password'), 'short{Enter}');
    expect(await screen.findByText('At least 10 characters.')).toBeInTheDocument();
    expect(screen.getByText('Enter your email.')).toBeInTheDocument();
    expect(screen.getByText('Enter your name.')).toBeInTheDocument();

    await user.type(screen.getByLabelText('Email'), 'ana@example.com');
    await user.type(screen.getByLabelText('Name'), 'Ana');
    await user.clear(screen.getByLabelText('Password'));
    await user.type(screen.getByLabelText('Password'), 'a-long-enough-password{Enter}');

    expect(await screen.findByRole('heading', { name: 'Check your email' })).toBeInTheDocument();
    expect(language).toBe('en');
  });
});
