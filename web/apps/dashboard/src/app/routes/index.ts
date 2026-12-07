import { createIdentityRoutes } from '@/modules/identity';
import { createTenancyRoutes, TenantSwitcherSlot } from '@/modules/tenancy';

import { rootRoute } from './root-route';

/**
 * Composes the route trees each module exposes. No logic here. The home page of identity goes
 * under the company guard of tenancy; tenancy's switcher fills identity's header slot.
 */
const identity = createIdentityRoutes(rootRoute, { headerSlot: TenantSwitcherSlot });
const tenancy = createTenancyRoutes({ root: rootRoute, authenticated: identity.authenticated });

export const routeTree = rootRoute.addChildren([
  ...identity.public,
  ...tenancy.public,
  identity.authenticated.addChildren([
    ...identity.accountChildren,
    ...tenancy.authenticated,
    tenancy.tenantLayout.addChildren([identity.home(tenancy.tenantLayout), ...tenancy.tenantChildren]),
  ]),
]);
