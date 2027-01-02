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
import { realtimeHandler } from '@/test/realtime-handler';
import { renderApp } from '@/test/render-app';

import type { RecorderDeps } from '../recorder';
import type { MediaDeps } from '../webrtc';
import { CallDock } from './call-dock';
import { InboxCallSettings } from './inbox-call-settings';

// Spec 0069 in the panel: a WhatsApp call rings in the call window, the agent answers with the
// microphone and hangs up; the admin turns calls on for an inbox; the «Llamadas» page lists them.

const server = setupServer();
beforeAll(() => server.listen());
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

const ACME = '0193a6a4-0000-7000-8000-00000000ac00';
const ME = '0193a6a4-0000-7000-8000-000000000002';
const INBOX = '0193a6a4-0000-7000-8000-0000000000b1';
const CONV = '0193a6a4-0000-7000-8000-0000000000c1';
const CALL = '0193a6a4-0000-7000-8000-0000000000d1';

function call(over: Record<string, unknown> = {}) {
  return {
    id: CALL,
    inbox_id: INBOX,
    inbox_name: 'Ventas WhatsApp',
    conversation_id: CONV,
    conversation_number: 42,
    contact_id: '',
    contact_name: 'Beto Ríos',
    direction: 'inbound',
    status: 'ringing',
    reason: null,
    accepted_by: null,
    rings_for_me: true,
    ringing_at: '2026-12-30T12:00:00Z',
    answered_at: null,
    ended_at: null,
    duration_seconds: null,
    sdp_offer: 'v=0 offer',
    ...over,
  };
}

/** A browser without a real microphone or network: the answer is always the same. */
function fakeMedia(): MediaDeps & { closed: () => boolean } {
  let closed = false;
  const stream = { getTracks: () => [], getAudioTracks: () => [] } as unknown as MediaStream;
  return {
    microphone: async () => stream,
    createPeer: () =>
      ({
        addTrack: () => {},
        set ontrack(_: unknown) {},
        setRemoteDescription: async () => {},
        createAnswer: async () => ({ type: 'answer', sdp: 'v=0 answer' }),
        setLocalDescription: async () => {},
        localDescription: { type: 'answer', sdp: 'v=0 answer' },
        iceGatheringState: 'complete',
        addEventListener: () => {},
        removeEventListener: () => {},
        close: () => {
          closed = true;
        },
      }) as unknown as RTCPeerConnection,
    closed: () => closed,
  };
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

describe('the call window', () => {
  it('rings, answers with the microphone and hangs up', async () => {
    const user = userEvent.setup();
    let state: 'ringing' | 'in_progress' | 'completed' = 'ringing';
    let answered: Record<string, unknown> | null = null;
    let ended = false;
    server.use(
      http.get('*/api/v1/calls/live', () =>
        HttpResponse.json({
          items:
            state === 'ringing'
              ? [call()]
              : state === 'in_progress'
                ? [
                    call({
                      status: 'in_progress',
                      accepted_by: ME,
                      rings_for_me: false,
                      answered_at: new Date().toISOString(),
                    }),
                  ]
                : [],
        }),
      ),
      http.post(`*/api/v1/calls/${CALL}/accept`, async ({ request }) => {
        answered = (await request.json()) as Record<string, unknown>;
        state = 'in_progress';
        return HttpResponse.json(call({ status: 'in_progress', accepted_by: ME }));
      }),
      http.post(`*/api/v1/calls/${CALL}/end`, () => {
        ended = true;
        state = 'completed';
        return HttpResponse.json(call({ status: 'completed', accepted_by: ME, duration_seconds: 5 }));
      }),
    );
    const media = fakeMedia();
    withRouter(<CallDock media={media} />);

    const ring = await screen.findByRole('alertdialog', { name: 'Llamada de WhatsApp: Beto Ríos' });
    expect(within(ring).getByText('Ventas WhatsApp · conversación #42')).toBeInTheDocument();
    await user.click(within(ring).getByRole('button', { name: 'Atender' }));
    await waitFor(() => expect(answered).toEqual({ sdp_answer: 'v=0 answer' }));

    expect(await screen.findByRole('button', { name: 'Colgar' })).toBeInTheDocument();
    expect(screen.getByText(/^En llamada · /)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Abrir conversación' })).toHaveAttribute('href', `/c/${CONV}`);
    await user.click(screen.getByRole('button', { name: 'Silenciar' }));
    expect(screen.getByRole('button', { name: 'Activar micrófono' })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Colgar' }));
    await waitFor(() => expect(ended).toBe(true));
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Colgar' })).not.toBeInTheDocument());
    expect(media.closed()).toBe(true);
  });

  it('records a call of an inbox that records them and says when it is complete', async () => {
    const user = userEvent.setup();
    let state: 'ringing' | 'in_progress' | 'completed' = 'ringing';
    const events: string[] = [];
    let emit: (b: Blob) => void = () => {};
    const recorder: RecorderDeps = {
      start: (_streams, onPart) => {
        emit = onPart;
        return {
          type: 'audio/webm',
          mixer: {
            add: () => {},
            stop: async () => {
              events.push('stopped');
            },
          },
        };
      },
      wait: async () => {},
    };
    server.use(
      http.get('*/api/v1/calls/live', () =>
        HttpResponse.json({
          items:
            state === 'ringing'
              ? [call({ record: true })]
              : state === 'in_progress'
                ? [
                    call({
                      status: 'in_progress',
                      accepted_by: ME,
                      rings_for_me: false,
                      answered_at: new Date().toISOString(),
                      record: true,
                    }),
                  ]
                : [],
        }),
      ),
      http.post(`*/api/v1/calls/${CALL}/accept`, () => {
        state = 'in_progress';
        return HttpResponse.json(call({ status: 'in_progress', accepted_by: ME, record: true }));
      }),
      http.post(`*/api/v1/calls/${CALL}/recording/parts/:n`, async ({ request, params }) => {
        const type = new URL(request.url).searchParams.get('type');
        events.push(`part ${params.n} ${type} ${(await request.arrayBuffer()).byteLength}`);
        return new HttpResponse(null, { status: 204 });
      }),
      http.post(`*/api/v1/calls/${CALL}/end`, () => {
        events.push('end');
        state = 'completed';
        return new HttpResponse(null, { status: 204 });
      }),
      http.post(`*/api/v1/calls/${CALL}/recording/finish`, () => {
        events.push('finish');
        return new HttpResponse(null, { status: 202 });
      }),
    );
    withRouter(<CallDock media={fakeMedia()} recorder={recorder} />);
    await user.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Atender' }));
    expect(await screen.findByText('Grabando')).toBeInTheDocument();
    emit(new Blob(['hola']));
    emit(new Blob(['chau!']));
    await user.click(screen.getByRole('button', { name: 'Colgar' }));
    await waitFor(() => expect(events).toContain('finish'));
    expect(events.filter((e) => e.startsWith('part'))).toEqual(['part 0 audio/webm 4', 'part 1 audio/webm 5']);
    expect(events.indexOf('stopped')).toBeLessThan(events.indexOf('finish'));
    expect(screen.queryByText('Grabando')).not.toBeInTheDocument();
  });

  it('lets the agent know when the customer hangs up', async () => {
    const user = userEvent.setup();
    let state: 'ringing' | 'in_progress' | 'completed' = 'ringing';
    server.use(
      http.get('*/api/v1/calls/live', () =>
        HttpResponse.json({
          items:
            state === 'ringing'
              ? [call()]
              : state === 'in_progress'
                ? [
                    call({
                      status: 'in_progress',
                      accepted_by: ME,
                      rings_for_me: false,
                      answered_at: new Date().toISOString(),
                    }),
                  ]
                : [],
        }),
      ),
      http.post(`*/api/v1/calls/${CALL}/accept`, () => {
        state = 'in_progress';
        return HttpResponse.json(call({ status: 'in_progress', accepted_by: ME }));
      }),
    );
    const media = fakeMedia();
    const qc = withRouter(<CallDock media={media} />);
    await user.click(within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Atender' }));
    expect(await screen.findByRole('button', { name: 'Colgar' })).toBeInTheDocument();
    // The customer hung up: calls.changed arrives and the live calls refetch.
    state = 'completed';
    await qc.invalidateQueries({ queryKey: ['calls'] });
    expect(await screen.findByText('La llamada terminó.')).toBeInTheDocument();
    expect(media.closed()).toBe(true);
  });

  it('says so when a colleague answered first', async () => {
    const user = userEvent.setup();
    server.use(
      http.get('*/api/v1/calls/live', () => HttpResponse.json({ items: [call()] })),
      http.post(`*/api/v1/calls/${CALL}/accept`, () =>
        HttpResponse.json({ code: 'call_taken', title: 'taken' }, { status: 409 }),
      ),
    );
    const media = fakeMedia();
    withRouter(<CallDock media={media} />);
    const ring = await screen.findByRole('alertdialog');
    await user.click(within(ring).getByRole('button', { name: 'Atender' }));
    expect(await screen.findByText('Otra persona atendió la llamada.')).toBeInTheDocument();
    expect(media.closed()).toBe(true);
  });

  it('declines a call', async () => {
    const user = userEvent.setup();
    let rejected = false;
    server.use(
      http.get('*/api/v1/calls/live', () => HttpResponse.json({ items: rejected ? [] : [call()] })),
      http.post(`*/api/v1/calls/${CALL}/reject`, () => {
        rejected = true;
        return HttpResponse.json(call());
      }),
    );
    withRouter(<CallDock media={fakeMedia()} />);
    const ring = await screen.findByRole('alertdialog');
    await user.click(within(ring).getByRole('button', { name: 'Rechazar' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
  });
});

function settings(over: Record<string, unknown> = {}) {
  return {
    enabled: false,
    missed_message: '',
    use_inbox_hours: false,
    callback_permission: false,
    permission_text: '',
    record: false,
    transcribe: false,
    version: 1,
    ...over,
  };
}

describe('the Llamadas tab of an inbox', () => {
  it('turns calls on with a message for missed calls', async () => {
    const user = userEvent.setup();
    let saved: Record<string, unknown> | null = null;
    server.use(
      http.get(`*/api/v1/inboxes/${INBOX}/call-settings`, () => HttpResponse.json(settings())),
      http.put(`*/api/v1/inboxes/${INBOX}/call-settings`, async ({ request }) => {
        saved = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json(settings({ ...saved, version: 2 }));
      }),
    );
    withRouter(<InboxCallSettings inboxId={INBOX} />);
    await user.click(await screen.findByRole('checkbox', { name: 'Recibir llamadas de WhatsApp en esta bandeja' }));
    await user.type(screen.getByLabelText('Mensaje después de una llamada perdida'), '  Te llamamos enseguida  ');
    await user.click(screen.getByRole('checkbox', { name: 'Solo en el horario de atención de la bandeja' }));
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(saved).not.toBeNull());
    expect(saved).toMatchObject({
      enabled: true,
      missed_message: 'Te llamamos enseguida',
      use_inbox_hours: true,
      version: 1,
    });
  });

  it('records calls and transcribes them only when they are recorded', async () => {
    const user = userEvent.setup();
    let saved: Record<string, unknown> | null = null;
    server.use(
      http.get(`*/api/v1/inboxes/${INBOX}/call-settings`, () => HttpResponse.json(settings({ enabled: true }))),
      http.put(`*/api/v1/inboxes/${INBOX}/call-settings`, async ({ request }) => {
        saved = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json(settings({ ...saved, version: 2 }));
      }),
    );
    withRouter(<InboxCallSettings inboxId={INBOX} />);
    const transcribe = await screen.findByRole('checkbox', { name: 'Transcribir las grabaciones con IA' });
    expect(transcribe).toBeDisabled();
    await user.click(screen.getByRole('checkbox', { name: 'Grabar las llamadas atendidas' }));
    expect(screen.getByText(/Avisa al cliente que la llamada se graba/)).toBeInTheDocument();
    await user.click(transcribe);
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    await waitFor(() => expect(saved).toMatchObject({ record: true, transcribe: true }));
  });

  it('says what Meta refused', async () => {
    const user = userEvent.setup();
    server.use(
      http.get(`*/api/v1/inboxes/${INBOX}/call-settings`, () => HttpResponse.json(settings())),
      http.put(`*/api/v1/inboxes/${INBOX}/call-settings`, () =>
        HttpResponse.json({ code: 'provider_rejected', title: 'no' }, { status: 422 }),
      ),
    );
    withRouter(<InboxCallSettings inboxId={INBOX} />);
    await user.click(await screen.findByRole('checkbox', { name: 'Recibir llamadas de WhatsApp en esta bandeja' }));
    await user.click(screen.getByRole('button', { name: 'Guardar' }));
    expect(await screen.findByText(/WhatsApp no aceptó el cambio/)).toBeInTheDocument();
  });
});

describe('the Llamadas page', () => {
  it('lists the calls and shows the missed ones', async () => {
    const user = userEvent.setup();
    const asked: string[] = [];
    server.use(
      realtimeHandler,
      getGetMeMockHandler({
        id: ME,
        email: 'bruno@example.com',
        display_name: 'Bruno Díaz',
        locale: 'es' as const,
        time_zone: 'UTC',
        email_verified: true,
      }),
      http.get('*/api/v1/me/tenants', () =>
        HttpResponse.json({
          items: [{ id: ACME, name: 'Acme', role: 'agent', last_used_at: null }],
          active_tenant_id: ACME,
        }),
      ),
      http.get('*/api/v1/calls/live', () => HttpResponse.json({ items: [] })),
      http.get('*/api/v1/me/call-availability', () => HttpResponse.json({ accepts_calls: false })),
      http.get('*/api/v1/calls', ({ request }) => {
        const status = new URL(request.url).searchParams.get('status') ?? '';
        asked.push(status);
        return HttpResponse.json({
          items: status
            ? [call({ status: 'missed', reason: 'nobody_answered', rings_for_me: false })]
            : [
                call({ status: 'completed', duration_seconds: 75, rings_for_me: false }),
                call({ id: 'x', status: 'missed', reason: 'nobody_answered', rings_for_me: false }),
              ],
          next_cursor: null,
        });
      }),
    );
    renderApp('/calls');
    expect(await screen.findByRole('heading', { name: 'Llamadas' })).toBeInTheDocument();
    expect(await screen.findByText('1:15')).toBeInTheDocument();
    expect(screen.getAllByRole('link', { name: 'Beto Ríos' })[0]).toHaveAttribute('href', `/c/${CONV}`);
    await user.click(screen.getByRole('button', { name: 'Perdidas' }));
    await waitFor(() => expect(asked).toContain('missed,rejected,no_answer'));
    await waitFor(() => expect(screen.queryByText('1:15')).not.toBeInTheDocument());
    expect(screen.getByText(/Nadie atendió/)).toBeInTheDocument();
  });
});
