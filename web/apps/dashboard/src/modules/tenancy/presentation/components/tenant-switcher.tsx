import { useTranslation } from 'react-i18next';

import { type Message, useTranslateMessage } from '@/shared/i18n/message';

import type { TenantSummary } from '../../domain/tenant';

export interface TenantSwitcherProps {
  activeId: string | undefined;
  tenants: TenantSummary[];
  pending: boolean;
  error?: Message;
  onSwitch: (id: string) => void;
}

/** The active company and the others with the role in each (spec 0004 §9). */
export function TenantSwitcher({ activeId, tenants, pending, error, onSwitch }: TenantSwitcherProps) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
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
        {tenants.map((company) => (
          <option key={company.id} value={company.id}>
            {company.name} · {t(`tenancy.roles.${company.role}`)}
          </option>
        ))}
      </select>
      {error ? <p role="alert">{translate(error)}</p> : null}
    </div>
  );
}
