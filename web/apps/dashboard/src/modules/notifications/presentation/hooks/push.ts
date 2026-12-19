import { useCallback, useEffect, useState } from 'react';

import { useContainer } from '@/shared/di/container-context';

import { PushEndpointRejectedError, PushNotConfiguredError } from '../../domain/errors';
import type { PushProblem, PushState } from '../../domain/push';

/** The service worker of the panel (spec 0030 §9.1), registered in main.tsx. */
async function registration(): Promise<ServiceWorkerRegistration | undefined> {
  if (!('serviceWorker' in navigator)) return undefined;
  return navigator.serviceWorker.ready;
}

function supported(): boolean {
  return (
    typeof window !== 'undefined' && 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window
  );
}

function keyBytes(base64url: string): Uint8Array<ArrayBuffer> {
  const pad = '='.repeat((4 - (base64url.length % 4)) % 4);
  const raw = atob((base64url + pad).replace(/-/g, '+').replace(/_/g, '/'));
  const out = new Uint8Array(new ArrayBuffer(raw.length));
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out;
}

function encode(buf: ArrayBuffer | null): string {
  if (!buf) return '';
  let s = '';
  for (const b of new Uint8Array(buf)) s += String.fromCharCode(b);
  return btoa(s).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

/** Turns browser pushes on and off for this browser in the active company (spec 0030 §4). */
export function usePushSubscription() {
  const c = useContainer();
  const [state, setState] = useState<PushState>('loading');
  const [problem, setProblem] = useState<PushProblem>(null);
  const [busy, setBusy] = useState(false);
  const [key, setKey] = useState<string | null>(null);

  useEffect(() => {
    let alive = true;
    void (async () => {
      if (!supported()) return alive && setState('unsupported');
      try {
        const k = await c.notifications.getPushKey();
        if (!alive) return;
        setKey(k);
        if (!k) return setState('not-configured');
        if (Notification.permission === 'denied') return setState('denied');
        const reg = await registration();
        const sub = await reg?.pushManager.getSubscription();
        if (alive) setState(sub ? 'on' : 'off');
      } catch {
        if (alive) setState('off');
      }
    })();
    return () => {
      alive = false;
    };
  }, [c]);

  const enable = useCallback(async () => {
    if (!key) return;
    setBusy(true);
    setProblem(null);
    try {
      const permission = await Notification.requestPermission();
      if (permission !== 'granted') {
        setState(permission === 'denied' ? 'denied' : 'off');
        setProblem(permission === 'denied' ? 'denied' : null);
        return;
      }
      const reg = await registration();
      if (!reg) throw new Error('no service worker');
      const sub =
        (await reg.pushManager.getSubscription()) ??
        (await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(key) }));
      await c.notifications.subscribe({
        endpoint: sub.endpoint,
        p256dh: encode(sub.getKey('p256dh')),
        auth: encode(sub.getKey('auth')),
      });
      setState('on');
    } catch (err) {
      setProblem(err instanceof PushNotConfiguredError ? 'not-configured' : 'failed');
      if (err instanceof PushEndpointRejectedError) setState('off');
    } finally {
      setBusy(false);
    }
  }, [c, key]);

  const disable = useCallback(async () => {
    setBusy(true);
    setProblem(null);
    try {
      const reg = await registration();
      const sub = await reg?.pushManager.getSubscription();
      if (sub) {
        await c.notifications.unsubscribe(sub.endpoint);
        await sub.unsubscribe();
      }
      setState('off');
    } catch {
      setProblem('failed');
    } finally {
      setBusy(false);
    }
  }, [c]);

  return { state, problem, busy, enable, disable };
}
