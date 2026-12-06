import { type AnyRoute, createRoute, lazyRouteComponent, redirect } from '@tanstack/react-router';
import { z } from 'zod';

import type { Container } from '@/shared/di/container';

import { currentUserQueryOptions } from './hooks/queries/use-current-user';

/** What beforeLoad needs from the router context (app/ defines the full RouterContext). */
interface Ctx {
  container: Container;
  queryClient: import('@tanstack/react-query').QueryClient;
}

const loginSearch = z.object({
  redirect: z.string().optional().catch(undefined),
  expired: z.literal(1).optional().catch(undefined),
});

/** The signed-in user: from the cache when present, otherwise GET /me (null on 401). */
const currentUser = (ctx: Ctx) => ctx.queryClient.ensureQueryData(currentUserQueryOptions(ctx.container));

/** Route tree of the identity module. app/routes composes it under the root (ADR-0036). */
export function createIdentityRoutes(root: AnyRoute) {
  const loginRoute = createRoute({
    getParentRoute: () => root,
    path: '/login',
    validateSearch: (search: Record<string, unknown>) => loginSearch.parse(search),
    // With a session, /login has nothing to do.
    beforeLoad: async ({ context }) => {
      if (await currentUser(context as Ctx)) throw redirect({ to: '/' });
    },
    // Lazy: the page code loads with its route, not in the initial bundle (ADR-0023).
    component: lazyRouteComponent(() => import('./pages/login-page'), 'LoginPage'),
  });

  // Layout route without path: the guard. The real authorization is the backend's; this is UX.
  const authenticatedRoute = createRoute({
    getParentRoute: () => root,
    id: 'authenticated',
    beforeLoad: async ({ context, location }) => {
      const user = await currentUser(context as Ctx);
      if (!user) throw redirect({ to: '/login', search: { redirect: location.href } });
      return { user };
    },
    component: lazyRouteComponent(() => import('./pages/authenticated-layout'), 'AuthenticatedLayout'),
  });

  const meRoute = createRoute({
    getParentRoute: () => authenticatedRoute,
    path: '/',
    component: lazyRouteComponent(() => import('./pages/me-page'), 'MePage'),
  });

  return [loginRoute, authenticatedRoute.addChildren([meRoute])] as const;
}
