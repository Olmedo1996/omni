import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { z } from 'zod';

const params = z.object({ tab: z.enum(['keys', 'webhooks']).optional().catch(undefined) });

/** Settings → Integraciones (spec 0043 §9), under the company-guarded layout app/ passes in. */
export function createApiKeysRoutes(parent: AnyRoute) {
  const page = createRoute({
    getParentRoute: () => parent,
    path: '/settings/integrations',
    validateSearch: (search: Record<string, unknown>) => params.parse(search),
    component: lazyRouteComponent(() => import('./pages/integrations-page'), 'IntegrationsPage'),
  });
  return [page] as const;
}
