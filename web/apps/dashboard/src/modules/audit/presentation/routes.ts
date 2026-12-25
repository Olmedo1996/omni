import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { z } from 'zod';

const params = z.object({
  actor_id: z.string().uuid().optional().catch(undefined),
  action: z.string().max(60).optional().catch(undefined),
  target_type: z.string().max(40).optional().catch(undefined),
  target_id: z.string().uuid().optional().catch(undefined),
  from: z
    .string()
    .regex(/^\d{4}-\d{2}-\d{2}$/)
    .optional()
    .catch(undefined),
  to: z
    .string()
    .regex(/^\d{4}-\d{2}-\d{2}$/)
    .optional()
    .catch(undefined),
});

export type AuditSearch = z.infer<typeof params>;

/** Settings → Registro de auditoría (spec 0050 §9), under the company-guarded layout. */
export function createAuditRoutes(parent: AnyRoute) {
  const page = createRoute({
    getParentRoute: () => parent,
    path: '/settings/audit',
    validateSearch: (search: Record<string, unknown>) => params.parse(search),
    component: lazyRouteComponent(() => import('./pages/audit-page'), 'AuditPage'),
  });
  return [page] as const;
}
