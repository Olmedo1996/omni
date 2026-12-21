import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** Settings → Attributes (spec 0038 §9), under the company-guarded layout app/ passes in. */
export function createAttributesRoutes(parent: AnyRoute) {
  const page = createRoute({
    getParentRoute: () => parent,
    path: '/settings/attributes',
    component: lazyRouteComponent(() => import('./pages/attributes-page'), 'AttributesPage'),
  });
  return [page] as const;
}
