/**
 * Where the dev server sends API and webhook calls: the API runs on :8080 in development and the
 * dashboard calls relative /api/... URLs. /webhooks too: the webhook URL of an inbox is built on
 * APP_PUBLIC_URL, which is this server in development. ws: the realtime gateway is a WebSocket on
 * /api/v1/realtime; without it the upgrade never reaches the API and new messages only show after
 * a reload. /help: the public help center (spec 0049) is served by the API on the panel's origin.
 */
export const devProxy = {
  '/api': { target: 'http://127.0.0.1:8080', ws: true },
  '/webhooks': 'http://127.0.0.1:8080',
  '/help': 'http://127.0.0.1:8080',
};
