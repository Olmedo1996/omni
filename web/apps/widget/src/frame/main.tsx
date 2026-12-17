// Entry of the iframe page (frame.html). It accepts messages only from the page that framed it,
// whose origin comes in the address (parent=) and must match each message's origin.

import { render } from 'preact';

import { originOf, readToFrame, type ToPage } from '../shared/protocol';
import { createApi } from './api';
import { App } from './app';
import { Controller, type Socket } from './controller';
import { ControllerContext } from './use-controller';
import './styles.css';

function connect(key: string, token: string, onFrame: (data: unknown) => void, onClose: () => void): Socket {
  const scheme = location.protocol === 'https:' ? 'wss:' : 'ws:';
  const ws = new WebSocket(`${scheme}//${location.host}/widget/v1/ws?key=${encodeURIComponent(key)}`, [
    'omni.widget.v1',
    `omni.token.${token}`,
  ]);
  ws.onmessage = (e) => {
    try {
      onFrame(JSON.parse(String(e.data)));
    } catch {
      // Not a frame of ours.
    }
  };
  ws.onclose = onClose;
  return {
    close() {
      ws.onclose = null;
      ws.close();
    },
  };
}

const parent = originOf(new URLSearchParams(location.search).get('parent') ?? '');
const root = document.getElementById('omni');
if (parent && root && window.parent !== window) {
  const post = (m: ToPage) => window.parent.postMessage(m, parent);
  const controller = new Controller({
    api: (creds) => createApi('', creds),
    post,
    connect,
    newId: () => crypto.randomUUID(),
    visible: () => document.visibilityState === 'visible',
    setTimeout: (fn, ms) => window.setTimeout(fn, ms),
    clearTimeout: (id) => window.clearTimeout(id as number),
    navigatorLanguage: navigator.language,
  });
  window.addEventListener('message', (e) => {
    if (e.source !== window.parent || e.origin !== parent) return;
    const m = readToFrame(e.data);
    if (m) controller.receive(m);
  });
  document.addEventListener('visibilitychange', () => controller.visibilityChanged());
  render(
    <ControllerContext.Provider value={controller}>
      <App />
    </ControllerContext.Provider>,
    root,
  );
  post({ v: 1, type: 'ready' });
}
