import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { z } from 'zod';

const params = z.object({ tab: z.enum(['rules', 'flows']).optional().catch(undefined) });

/** Settings → Automations (spec 0031 §9), under the company-guarded layout app/ passes in. */
export function createAutomationsRoutes(parent: AnyRoute) {
  return [
    createRoute({
      getParentRoute: () => parent,
      path: '/settings/automations',
      validateSearch: (search: Record<string, unknown>) => params.parse(search),
      component: lazyRouteComponent(() => import('./pages/automations-page'), 'AutomationsPage'),
    }),
  ] as const;
}
