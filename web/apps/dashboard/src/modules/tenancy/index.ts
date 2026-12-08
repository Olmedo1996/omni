// Public API of the tenancy module: app/ and other modules import only from here.
export { ActiveTenantChangedError, NoActiveTenantError } from './domain/errors';
export type { ActiveTenant } from './domain/tenant';
export { useActiveTenant } from './presentation/hooks/queries';
export { TenantSwitcherSlot } from './presentation/pages/tenant-switcher-slot';
export { createTenancyRoutes } from './presentation/routes';
