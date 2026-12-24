import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** Settings → Integraciones (spec 0043 §9), under the company-guarded layout app/ passes in. */
export function createApiKeysRoutes(parent: AnyRoute) {
  const page = createRoute({
    getParentRoute: () => parent,
    path: '/settings/integrations',
    component: lazyRouteComponent(() => import('./pages/integrations-page'), 'IntegrationsPage'),
  });
  return [page] as const;
}
