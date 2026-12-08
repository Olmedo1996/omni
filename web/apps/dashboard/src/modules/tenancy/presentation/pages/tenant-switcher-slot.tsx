import { TenantSwitcher } from '../components/tenant-switcher';
import { useSwitchTenant } from '../hooks/mutations';
import { useActiveTenant, useMyTenants } from '../hooks/queries';
import { errorMessage } from '../view-models/messages';

/** The switcher, connected: app/ places it in the header slot of the authenticated layout. */
export function TenantSwitcherSlot() {
  const mine = useMyTenants();
  const active = useActiveTenant();
  const switchTenant = useSwitchTenant();
  return (
    <TenantSwitcher
      activeId={active.data?.id}
      tenants={mine.data?.items ?? []}
      pending={switchTenant.isPending}
      error={switchTenant.error ? errorMessage(switchTenant.error) : undefined}
      // The menu also reports the one already chosen: switching to it would empty the screen.
      onSwitch={(id) => {
        if (id !== active.data?.id) switchTenant.mutate(id);
      }}
    />
  );
}
