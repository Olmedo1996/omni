import { createRouter, type RouterHistory } from '@tanstack/react-router';
import { NotFound } from './layout/not-found';
import { RouteError, RoutePending } from './layout/route-error';
import { routeTree } from './routes';
import type { RouterContext } from './routes/root-route';

/** `history` is for tests (memory history); the app uses the browser's. */
export function createAppRouter(context: RouterContext, history?: RouterHistory) {
  return createRouter({
    routeTree,
    context,
    history,
    defaultPreload: 'intent',
    // ADR-0023: navigations use View Transitions from the start.
    defaultViewTransition: true,
    defaultNotFoundComponent: NotFound,
    defaultErrorComponent: RouteError,
    defaultPendingComponent: RoutePending,
  });
}

declare module '@tanstack/react-router' {
  interface Register {
    router: ReturnType<typeof createAppRouter>;
  }
}
