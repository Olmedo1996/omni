import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** Route tree of the identity module. app/routes composes it under the root (ADR-0036). */
export function createIdentityRoutes(root: AnyRoute) {
  const meRoute = createRoute({
    getParentRoute: () => root,
    path: '/',
    // Lazy: the page code loads with its route, not in the initial bundle (ADR-0023).
    component: lazyRouteComponent(() => import('./pages/me-page'), 'MePage'),
  });
  return [meRoute] as const;
}
