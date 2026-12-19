import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { z } from 'zod';

import { GROUPS, METRICS, PRESETS } from '../domain/reports';

const TABS = ['summary', 'agents', 'teams', 'inboxes'] as const;
export type Tab = (typeof TABS)[number];

/**
 * `/reports?range=30&group=week&tab=agents…` (spec 0033 §9): the choices live in the address,
 * so a report can be shared with a teammate. The page checks them again.
 */
export const reportParams = z.object({
  range: z.enum(PRESETS).optional().catch(undefined),
  group: z.enum(GROUPS).optional().catch(undefined),
  tab: z.enum(TABS).optional().catch(undefined),
  metric: z.enum(METRICS).optional().catch(undefined),
  inbox: z.string().uuid().optional().catch(undefined),
  team: z.string().uuid().optional().catch(undefined),
  agent: z.string().uuid().optional().catch(undefined),
  bh: z.boolean().optional().catch(undefined),
});

export type ReportParams = z.infer<typeof reportParams>;

export const meParams = z.object({
  range: z.enum(PRESETS).optional().catch(undefined),
  bh: z.boolean().optional().catch(undefined),
});

export type MeParams = z.infer<typeof meParams>;

/** The reports screens, under the company-guarded layout app/ passes in. */
export function createReportsRoutes(parent: AnyRoute) {
  return [
    createRoute({
      getParentRoute: () => parent,
      path: '/reports',
      validateSearch: (search: Record<string, unknown>) => reportParams.parse(search),
      component: lazyRouteComponent(() => import('./pages/reports-page'), 'ReportsPage'),
    }),
    createRoute({
      getParentRoute: () => parent,
      path: '/reports/me',
      validateSearch: (search: Record<string, unknown>) => meParams.parse(search),
      component: lazyRouteComponent(() => import('./pages/my-metrics-page'), 'MyMetricsPage'),
    }),
  ] as const;
}
