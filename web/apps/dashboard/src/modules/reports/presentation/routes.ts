import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { z } from 'zod';

import { GROUPS, METRICS, PRESETS, type Preset } from '../domain/reports';

const TABS = ['summary', 'agents', 'teams', 'inboxes', 'sla', 'csat', 'assistant', 'tone'] as const;

// The range goes in the address as a number (`?range=7`): the router writes a string that looks
// like a number in quotes (`?range=%227%22`), and a link written by hand would not match.
const range = z
  .preprocess((v) => (typeof v === 'string' ? Number(v) : v), z.number())
  .refine((n) => (PRESETS as readonly string[]).includes(String(n)))
  .optional()
  .catch(undefined);

/** The preset of a range in the address; 30 days when it has none. */
export const presetOf = (n: number | undefined): Preset => (n === undefined ? '30' : (String(n) as Preset));
export type Tab = (typeof TABS)[number];

/**
 * `/reports?range=30&group=week&tab=agents…` (spec 0033 §9): the choices live in the address,
 * so a report can be shared with a teammate. The page checks them again.
 */
export const reportParams = z.object({
  range,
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
  range,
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
