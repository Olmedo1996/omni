import type { SessionRow } from '../view-models/profile';

export interface SessionsListProps {
  /** Undefined while loading. */
  rows?: SessionRow[];
  loadError?: string;
  actionError?: string;
  pending: boolean;
  onRevoke: (row: SessionRow) => void;
  onRevokeOthers: () => void;
}

export function SessionsList({ rows, loadError, actionError, pending, onRevoke, onRevokeOthers }: SessionsListProps) {
  return (
    <section aria-labelledby="sessions-title">
      <h2 id="sessions-title">Sesiones activas</h2>
      {loadError ? <p role="alert">{loadError}</p> : null}
      {rows === undefined && !loadError ? <p role="status">Cargando…</p> : null}
      {rows ? (
        <ul aria-labelledby="sessions-title">
          {rows.map((row) => (
            <li key={row.id}>
              <strong>{row.device}</strong>
              {row.current ? ' (este navegador)' : null}
              <br />
              <span>{row.detail}</span>{' '}
              <button
                type="button"
                disabled={pending}
                aria-label={row.current ? 'Cerrar esta sesión' : `Cerrar la sesión de ${row.device}`}
                onClick={() => onRevoke(row)}
              >
                Cerrar
              </button>
            </li>
          ))}
        </ul>
      ) : null}
      {actionError ? <p role="alert">{actionError}</p> : null}
      {rows?.some((r) => !r.current) ? (
        <button type="button" disabled={pending} onClick={onRevokeOthers}>
          Cerrar las demás sesiones
        </button>
      ) : null}
    </section>
  );
}
