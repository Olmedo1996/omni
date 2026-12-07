import type { TenantSummary } from '../../domain/tenant';
import { ROLE_LABELS } from '../view-models/messages';

export interface TenantSwitcherProps {
  activeId: string | undefined;
  tenants: TenantSummary[];
  pending: boolean;
  error?: string;
  onSwitch: (id: string) => void;
}

/** The active company and the others with the role in each (spec 0004 §9). */
export function TenantSwitcher({ activeId, tenants, pending, error, onSwitch }: TenantSwitcherProps) {
  if (tenants.length === 0) return null;
  return (
    <div>
      <label htmlFor="tenant-switcher">Empresa</label>{' '}
      <select
        id="tenant-switcher"
        value={activeId ?? ''}
        disabled={pending}
        aria-busy={pending || undefined}
        onChange={(e) => onSwitch(e.target.value)}
      >
        {tenants.map((t) => (
          <option key={t.id} value={t.id}>
            {t.name} · {ROLE_LABELS[t.role]}
          </option>
        ))}
      </select>
      {error ? <p role="alert">{error}</p> : null}
    </div>
  );
}
