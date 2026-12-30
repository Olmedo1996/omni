import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** «Llamadas» (spec 0069), under the company-guarded layout. */
export function createCallsRoutes(parent: AnyRoute) {
  const list = createRoute({
    getParentRoute: () => parent,
    path: '/calls',
    component: lazyRouteComponent(() => import('./pages/calls-page'), 'CallsPage'),
  });
  return [list] as const;
}
