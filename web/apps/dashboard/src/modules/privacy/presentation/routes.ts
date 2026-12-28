import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** Settings → Datos sensibles (spec 0066 §9), under the company-guarded layout. */
export function createPrivacyRoutes(parent: AnyRoute) {
  const page = createRoute({
    getParentRoute: () => parent,
    path: '/settings/security/sensitive-data',
    component: lazyRouteComponent(() => import('./pages/sensitive-data-page'), 'SensitiveDataPage'),
  });
  return [page] as const;
}
