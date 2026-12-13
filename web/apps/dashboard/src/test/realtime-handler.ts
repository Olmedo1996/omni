import { ws } from 'msw';

/**
 * The inbox opens a live connection (spec 0013); in tests it is a socket that opens and stays
 * quiet. The connection has its own tests (hooks/realtime.test.ts).
 */
export const realtimeHandler = ws.link('*/api/v1/realtime').addEventListener('connection', () => {});
