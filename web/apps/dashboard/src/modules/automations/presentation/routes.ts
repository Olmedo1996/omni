import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** Settings → Automations (spec 0031 §9), under the company-guarded layout app/ passes in. */
export function createAutomationsRoutes(parent: AnyRoute) {
  return [
    createRoute({
      getParentRoute: () => parent,
      path: '/settings/automations',
      component: lazyRouteComponent(() => import('./pages/automations-page'), 'AutomationsPage'),
    }),
  ] as const;
}
