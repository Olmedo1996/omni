import { createRoute } from '@tanstack/react-router';
import { createElement } from 'react';

import { AuthenticatedLayout, createIdentityRoutes } from '@/modules/identity';
import { createTenancyRoutes, TenantSwitcherSlot } from '@/modules/tenancy';

import { CentredLayout, PublicLayout } from '../layout/public-layout';
import { rootRoute } from './root-route';

/**
 * Composes the route trees each module exposes with the layouts of the app: no logic here.
 * Without session: `public`. Behind identity's guard: `centred` (no menu) and `shell`, where
 * tenancy's switcher fills the header and identity's home goes under tenancy's company guard.
 */
const publicLayout = createRoute({
  getParentRoute: () => rootRoute,
  id: 'public',
  component: () => createElement(PublicLayout),
});
const identity = createIdentityRoutes({ root: rootRoute, publicLayout });
const centred = createRoute({ getParentRoute: () => identity.authenticated, id: 'centred', component: CentredLayout });
const shell = createRoute({
  getParentRoute: () => identity.authenticated,
  id: 'shell',
  component: () => createElement(AuthenticatedLayout, { headerSlot: TenantSwitcherSlot }),
});
const tenancy = createTenancyRoutes({ publicLayout, centred, shell });

export const routeTree = rootRoute.addChildren([
  publicLayout.addChildren([...identity.public, ...tenancy.public]),
  identity.authenticated.addChildren([
    centred.addChildren([...tenancy.centred]),
    shell.addChildren([
      ...identity.account(shell),
      tenancy.tenantLayout.addChildren([identity.home(tenancy.tenantLayout), ...tenancy.tenantChildren]),
    ]),
  ]),
]);
