import { useEffect, useState } from 'react';

import type { MeState } from '../view-models/me-state';

// Fixed Spanish texts until spec 0006 adds i18n and packages/ui.

/** Shows "Cargando…" only if loading lasts more than delayMs, to avoid a flash. */
function DelayedLoading({ delayMs = 200 }: { delayMs?: number }) {
  const [visible, setVisible] = useState(false);
  useEffect(() => {
    const t = setTimeout(() => setVisible(true), delayMs);
    return () => clearTimeout(t);
  }, [delayMs]);
  return visible ? <p role="status">Cargando…</p> : null;
}

export interface MeCardProps {
  state: MeState;
  onRetry: () => void;
}

export function MeCard({ state, onRetry }: MeCardProps) {
  switch (state.kind) {
    case 'loading':
      return <DelayedLoading />;
    case 'ok':
      return (
        <section>
          <h1>Hola, {state.displayName}</h1>
          <p>{state.email}</p>
        </section>
      );
    case 'unauthenticated':
      return <p>No has iniciado sesión</p>;
    case 'error':
      return (
        <section role="alert">
          <p>No se pudo conectar con el servidor</p>
          <button type="button" onClick={onRetry}>
            Reintentar
          </button>
        </section>
      );
  }
}
