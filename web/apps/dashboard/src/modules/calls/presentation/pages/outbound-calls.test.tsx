import { getGetMeMockHandler } from '@omni/api-client/msw';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
} from '@tanstack/react-router';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { HttpResponse, http } from 'msw';
import { setupServer } from 'msw/node';
import type { ReactNode } from 'react';
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';

import { createContainer } from '@/shared/di/container';
import { ContainerProvider } from '@/shared/di/container-context';

import type { MediaDeps } from '../webrtc';
import { ConversationCallButton } from './call-button';
import { CallDock } from './call-dock';

// Spec 0069 §9 in the panel: the agent asks the customer for permission, then calls them from
// the conversation; the call window says it is calling, connects when the phone answers, sends
// keypad tones and hangs up.

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

const ME = '0193a6a4-0000-7000-8000-000000000002';
const INBOX = '0193a6a4-0000-7000-8000-0000000000b1';
const CONV = '0193a6a4-0000-7000-8000-0000000000c1';
const CALL = '0193a6a4-0000-7000-8000-0000000000d2';

const me = getGetMeMockHandler({
  id: ME,
  email: 'bruno@example.com',
  display_name: 'Bruno Díaz',
  locale: 'es' as const,
  time_zone: 'UTC',
  email_verified: true,
});

function permission(over: Record<string, unknown> = {}) {
  return {
    enabled: true,
    status: 'none',
    expires_at: null,
    requested_at: null,
    requested_by: null,
    can_request: true,
    can_call: false,
    ...over,
  };
}

function outCall(over: Record<string, unknown> = {}) {
  return {
    id: CALL,
    inbox_id: INBOX,
    inbox_name: 'Ventas WhatsApp',
    conversation_id: CONV,
    conversation_number: 42,
    contact_id: '',
    contact_name: 'Beto Ríos',
    direction: 'outbound',
    status: 'ringing',
    reason: null,
    accepted_by: null,
    started_by: ME,
    rings_for_me: false,
    ringing_at: '2026-12-30T12:00:00Z',
    answered_at: null,
    ended_at: null,
    duration_seconds: null,
    sdp_offer: null,
    sdp_answer: null,
    ...over,
  };
}

/** A browser without a microphone or network: it records the answer it gets and the tones. */
function fakeMedia() {
  const seen = { remote: '', tones: [] as string[], closed: false };
  const stream = { getTracks: () => [], getAudioTracks: () => [] } as unknown as MediaStream;
  let remote: RTCSessionDescriptionInit | null = null;
  const media: MediaDeps = {
    microphone: async () => stream,
    createPeer: () =>
      ({
        addTrack: () => {},
        set ontrack(_: unknown) {},
        get remoteDescription() {
          return remote;
        },
        setRemoteDescription: async (d: RTCSessionDescriptionInit) => {
          remote = d;
          seen.remote = d.sdp ?? '';
        },
        createOffer: async () => ({ type: 'offer', sdp: 'v=0 offer' }),
        setLocalDescription: async () => {},
        localDescription: { type: 'offer', sdp: 'v=0 offer' },
        iceGatheringState: 'complete',
        getSenders: () => [
          {
            track: { kind: 'audio' },
            dtmf: { canInsertDTMF: true, insertDTMF: (d: string) => seen.tones.push(d) },
          },
        ],
        addEventListener: () => {},
        removeEventListener: () => {},
        close: () => {
          seen.closed = true;
        },
      }) as unknown as RTCPeerConnection,
  };
  return { media, seen };
}

function withRouter(children: ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const root = createRootRoute({ component: () => <Outlet /> });
  const home = createRoute({ getParentRoute: () => root, path: '/', component: () => children });
  const conv = createRoute({ getParentRoute: () => root, path: '/c/$conversationId', component: () => null });
  const router = createRouter({
    routeTree: root.addChildren([home, conv]),
    history: createMemoryHistory({ initialEntries: ['/'] }),
  });
  render(
    <QueryClientProvider client={qc}>
      <ContainerProvider container={createContainer()}>
        <RouterProvider router={router} />
      </ContainerProvider>
    </QueryClientProvider>,
  );
  return qc;
}

describe('calling a customer from a conversation', () => {
  it('asks for permission once and then waits for the customer', async () => {
    const user = userEvent.setup();
    let asked = 0;
    server.use(
      http.get(`*/api/v1/conversations/${CONV}/call-permission`, () =>
        HttpResponse.json(asked ? permission({ status: 'requested', can_request: false }) : permission()),
      ),
      http.post(`*/api/v1/conversations/${CONV}/call-permission`, () => {
        asked++;
        return HttpResponse.json(permission({ status: 'requested', can_request: false }), { status: 202 });
      }),
    );
    withRouter(<ConversationCallButton conversationId={CONV} />);
    await user.click(await screen.findByRole('button', { name: 'Pedir permiso para llamar' }));
    expect(await screen.findByText('Esperando que el cliente acepte las llamadas')).toBeInTheDocument();
    expect(asked).toBe(1);
    expect(screen.queryByRole('button', { name: 'Pedir permiso para llamar' })).not.toBeInTheDocument();
  });

  it('says when the customer was already asked today', async () => {
    const user = userEvent.setup();
    server.use(
      http.get(`*/api/v1/conversations/${CONV}/call-permission`, () => HttpResponse.json(permission())),
      http.post(`*/api/v1/conversations/${CONV}/call-permission`, () =>
        HttpResponse.json({ code: 'permission_recently_requested' }, { status: 409 }),
      ),
    );
    withRouter(<ConversationCallButton conversationId={CONV} />);
    await user.click(await screen.findByRole('button', { name: 'Pedir permiso para llamar' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Ya le pedimos permiso hoy');
  });

  it('shows nothing when the inbox does not take calls', async () => {
    let read = false;
    server.use(
      http.get(`*/api/v1/conversations/${CONV}/call-permission`, () => {
        read = true;
        return HttpResponse.json(permission({ enabled: false }));
      }),
    );
    withRouter(<ConversationCallButton conversationId={CONV} />);
    await waitFor(() => expect(read).toBe(true));
    expect(screen.queryByTestId('conversation-call')).not.toBeInTheDocument();
  });

  it('calls, connects when the phone answers, sends tones and hangs up', async () => {
    const user = userEvent.setup();
    let state: 'none' | 'ringing' | 'answered' | 'in_progress' | 'done' = 'none';
    let offered: Record<string, unknown> | null = null;
    let ended = false;
    server.use(
      me,
      http.get(`*/api/v1/conversations/${CONV}/call-permission`, () =>
        HttpResponse.json(permission({ status: 'temporary', can_request: false, can_call: true })),
      ),
      http.post(`*/api/v1/conversations/${CONV}/calls`, async ({ request }) => {
        offered = (await request.json()) as Record<string, unknown>;
        state = 'ringing';
        return HttpResponse.json(outCall(), { status: 201 });
      }),
      http.get('*/api/v1/calls/live', () => {
        switch (state) {
          case 'ringing':
            return HttpResponse.json({ items: [outCall()] });
          case 'answered':
            return HttpResponse.json({ items: [outCall({ sdp_answer: 'v=0 phone answer' })] });
          case 'in_progress':
            return HttpResponse.json({
              items: [
                outCall({
                  status: 'in_progress',
                  accepted_by: ME,
                  answered_at: new Date().toISOString(),
                  sdp_answer: 'v=0 phone answer',
                }),
              ],
            });
          default:
            return HttpResponse.json({ items: [] });
        }
      }),
      http.post(`*/api/v1/calls/${CALL}/end`, () => {
        ended = true;
        state = 'done';
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const { media, seen } = fakeMedia();
    const qc = withRouter(
      <>
        <ConversationCallButton conversationId={CONV} media={media} />
        <CallDock media={media} />
      </>,
    );
    await user.click(await screen.findByRole('button', { name: /^Llamar/ }));
    await waitFor(() => expect(offered).toEqual({ sdp_offer: 'v=0 offer' }));
    expect(await screen.findByText('Llamando por WhatsApp')).toBeInTheDocument();
    expect(screen.getByText('Suena en el teléfono del cliente…')).toBeInTheDocument();

    // The customer's phone answers, then takes the call.
    state = 'answered';
    await qc.invalidateQueries({ queryKey: ['calls'] });
    await waitFor(() => expect(seen.remote).toBe('v=0 phone answer'));
    state = 'in_progress';
    await qc.invalidateQueries({ queryKey: ['calls'] });
    expect(await screen.findByRole('button', { name: 'Colgar' })).toBeInTheDocument();
    expect(screen.getByText(/^En llamada · /)).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Teclado' }));
    const pad = screen.getByRole('group', { name: 'Teclado' });
    await user.click(within(pad).getByRole('button', { name: 'Tono 1' }));
    await user.click(within(pad).getByRole('button', { name: 'Tono #' }));
    expect(seen.tones).toEqual(['1', '#']);
    expect(within(pad).getByText('1#')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Colgar' }));
    await waitFor(() => expect(ended).toBe(true));
    expect(seen.closed).toBe(true);
  });

  it('tells the agent when the customer did not answer', async () => {
    const user = userEvent.setup();
    let state: 'none' | 'ringing' | 'done' = 'none';
    server.use(
      me,
      http.get(`*/api/v1/conversations/${CONV}/call-permission`, () =>
        HttpResponse.json(permission({ status: 'permanent', can_request: false, can_call: true })),
      ),
      http.post(`*/api/v1/conversations/${CONV}/calls`, () => {
        state = 'ringing';
        return HttpResponse.json(outCall(), { status: 201 });
      }),
      http.get('*/api/v1/calls/live', () => HttpResponse.json({ items: state === 'ringing' ? [outCall()] : [] })),
    );
    const { media, seen } = fakeMedia();
    const qc = withRouter(
      <>
        <ConversationCallButton conversationId={CONV} media={media} />
        <CallDock media={media} />
      </>,
    );
    await user.click(await screen.findByRole('button', { name: /^Llamar/ }));
    expect(await screen.findByText('Llamando por WhatsApp')).toBeInTheDocument();
    state = 'done';
    await qc.invalidateQueries({ queryKey: ['calls'] });
    expect(await screen.findByText('El cliente no atendió la llamada.')).toBeInTheDocument();
    expect(seen.closed).toBe(true);
  });

  it('asks for permission again when WhatsApp says the customer does not allow it', async () => {
    const user = userEvent.setup();
    server.use(
      http.get(`*/api/v1/conversations/${CONV}/call-permission`, () =>
        HttpResponse.json(permission({ status: 'temporary', can_request: false, can_call: true })),
      ),
      http.post(`*/api/v1/conversations/${CONV}/calls`, () =>
        HttpResponse.json({ code: 'call_permission_needed' }, { status: 409 }),
      ),
    );
    const { media, seen } = fakeMedia();
    withRouter(<ConversationCallButton conversationId={CONV} media={media} />);
    await user.click(await screen.findByRole('button', { name: /^Llamar/ }));
    expect(await screen.findByRole('alert')).toHaveTextContent('El cliente todavía no permite que lo llames');
    expect(seen.closed).toBe(true);
  });
});
