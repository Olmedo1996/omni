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

const tokenSearch = z.object({ token: z.string().optional().catch(undefined) });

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

  // Public pages of the account journeys (spec 0003 §9).
  const signupRoute = createRoute({
    getParentRoute: () => root,
    path: '/signup',
    component: lazyRouteComponent(() => import('./pages/signup-page'), 'SignupPage'),
  });
  const verifyEmailRoute = createRoute({
    getParentRoute: () => root,
    path: '/verify-email',
    validateSearch: (search: Record<string, unknown>) => tokenSearch.parse(search),
    component: lazyRouteComponent(() => import('./pages/verify-email-page'), 'VerifyEmailPage'),
  });
  const forgotPasswordRoute = createRoute({
    getParentRoute: () => root,
    path: '/forgot-password',
    component: lazyRouteComponent(() => import('./pages/forgot-password-page'), 'ForgotPasswordPage'),
  });
  const resetPasswordRoute = createRoute({
    getParentRoute: () => root,
    path: '/reset-password',
    validateSearch: (search: Record<string, unknown>) => tokenSearch.parse(search),
    component: lazyRouteComponent(() => import('./pages/reset-password-page'), 'ResetPasswordPage'),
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

  const profileRoute = createRoute({
    getParentRoute: () => authenticatedRoute,
    path: '/settings/profile',
    component: lazyRouteComponent(() => import('./pages/profile-page'), 'ProfilePage'),
  });

  return [
    loginRoute,
    signupRoute,
    verifyEmailRoute,
    forgotPasswordRoute,
    resetPasswordRoute,
    authenticatedRoute.addChildren([meRoute, profileRoute]),
  ] as const;
}
