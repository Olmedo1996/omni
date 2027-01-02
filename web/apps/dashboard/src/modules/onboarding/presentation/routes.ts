import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** Settings → Primeros pasos (spec 0071), under the company-guarded layout. */
export function createOnboardingRoutes(parent: AnyRoute) {
  const page = createRoute({
    getParentRoute: () => parent,
    path: '/settings/start',
    component: lazyRouteComponent(() => import('./pages/first-steps-page'), 'FirstStepsPage'),
  });
  return [page] as const;
}
