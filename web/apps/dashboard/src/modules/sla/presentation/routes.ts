import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** Settings → SLA (spec 0034 §9), under the company-guarded layout app/ passes in. */
export function createSlaRoutes(parent: AnyRoute) {
  const policies = createRoute({
    getParentRoute: () => parent,
    path: '/automation/sla',
    component: lazyRouteComponent(() => import('./pages/sla-policies-page'), 'SlaPoliciesPage'),
  });
  return [policies] as const;
}
