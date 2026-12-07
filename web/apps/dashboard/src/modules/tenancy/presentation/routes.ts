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
 * Route tree of the tenancy module (spec 0004 plan §7). `root` is the root route; `authenticated`
 * is identity's guard (session required). app/routes composes the result:
 * - `public`: /invite and /setup, with or without a session;
 * - `authenticated`: /welcome, under identity's guard;
 * - `tenantLayout`: a layout route without path that requires an active company (choosing the most
 *   recent one, or /welcome); `tenantChildren` go under it, and app/ puts identity's home there.
 */
export function createTenancyRoutes({ root, authenticated }: { root: AnyRoute; authenticated: AnyRoute }) {
  const inviteRoute = createRoute({
    getParentRoute: () => root,
    path: '/invite',
    validateSearch: (search: Record<string, unknown>) => tokenSearch.parse(search),
    component: lazyRouteComponent(() => import('./pages/invite-page'), 'InvitePage'),
  });
  const setupRoute = createRoute({
    getParentRoute: () => root,
    path: '/setup',
    component: lazyRouteComponent(() => import('./pages/setup-page'), 'SetupPage'),
  });

  const welcomeRoute = createRoute({
    getParentRoute: () => authenticated,
    path: '/welcome',
    // With a company, there is nothing to welcome to.
    beforeLoad: async ({ context }) => {
      if (await activeTenant(context as Ctx)) throw redirect({ to: '/' });
    },
    component: lazyRouteComponent(() => import('./pages/welcome-page'), 'WelcomePage'),
  });

  const tenantLayout = createRoute({
    getParentRoute: () => authenticated,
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

  return {
    public: [inviteRoute, setupRoute] as const,
    authenticated: [welcomeRoute] as const,
    tenantLayout,
    tenantChildren: [generalRoute, membersRoute] as const,
  };
}
