import type { QueryClient } from '@tanstack/react-query';
import { type AnyRoute, createRoute, lazyRouteComponent, redirect } from '@tanstack/react-router';
import { z } from 'zod';

import type { Container } from '@/shared/di/container';

import { activeTenantQueryOptions } from './hooks/queries';

/** What beforeLoad needs from the router context (app/ defines the full RouterContext). */
interface Ctx {
  container: Container;
  queryClient: QueryClient;
}

const tokenSearch = z.object({ token: z.string().max(200).optional().catch(undefined) });

const activeTenant = (ctx: Ctx) => ctx.queryClient.ensureQueryData(activeTenantQueryOptions(ctx.container));

/**
 * Route tree of the tenancy module (spec 0004 plan §7). The parents are layouts without path that
 * app/routes composes:
 * - `public`: /invite and /setup, with or without a session, under `publicLayout`;
 * - `centred`: /welcome, behind the guard and without menu;
 * - `tenantLayout`: under `shell`, requires an active company (choosing the most recent one, or
 *   /welcome); `tenantChildren` go under it, and app/ puts the inbox there.
 */
export function createTenancyRoutes({
  publicLayout,
  centred,
  shell,
}: {
  publicLayout: AnyRoute;
  centred: AnyRoute;
  shell: AnyRoute;
}) {
  const inviteRoute = createRoute({
    getParentRoute: () => publicLayout,
    path: '/invite',
    validateSearch: (search: Record<string, unknown>) => tokenSearch.parse(search),
    component: lazyRouteComponent(() => import('./pages/invite-page'), 'InvitePage'),
  });
  const setupRoute = createRoute({
    getParentRoute: () => publicLayout,
    path: '/setup',
    component: lazyRouteComponent(() => import('./pages/setup-page'), 'SetupPage'),
  });

  const welcomeRoute = createRoute({
    getParentRoute: () => centred,
    path: '/welcome',
    // With a company, there is nothing to welcome to.
    beforeLoad: async ({ context }) => {
      if (await activeTenant(context as Ctx)) throw redirect({ to: '/' });
    },
    component: lazyRouteComponent(() => import('./pages/welcome-page'), 'WelcomePage'),
  });

  const tenantLayout = createRoute({
    getParentRoute: () => shell,
    id: 'tenant',
    beforeLoad: async ({ context }) => {
      const tenant = await activeTenant(context as Ctx);
      if (!tenant) throw redirect({ to: '/welcome' });
      return { tenant };
    },
  });

  const generalRoute = createRoute({
    getParentRoute: () => tenantLayout,
    path: '/settings/general',
    component: lazyRouteComponent(() => import('./pages/general-settings-page'), 'GeneralSettingsPage'),
  });
  const membersRoute = createRoute({
    getParentRoute: () => tenantLayout,
    path: '/settings/members',
    component: lazyRouteComponent(() => import('./pages/members-page'), 'MembersPage'),
  });

  const rolesRoute = createRoute({
    getParentRoute: () => tenantLayout,
    path: '/settings/roles',
    component: lazyRouteComponent(() => import('./pages/roles-page'), 'RolesPage'),
  });

  const appearanceRoute = createRoute({
    getParentRoute: () => tenantLayout,
    path: '/settings/appearance',
    component: lazyRouteComponent(() => import('./pages/appearance-page'), 'AppearancePage'),
  });

  return {
    public: [inviteRoute, setupRoute] as const,
    centred: [welcomeRoute] as const,
    tenantLayout,
    tenantChildren: [generalRoute, membersRoute, rolesRoute, appearanceRoute] as const,
  };
}
