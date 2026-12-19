import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { z } from 'zod';

import { KINDS, RANGES, SENDERS, STATUSES } from '../domain/search';

const list = <T extends z.ZodTypeAny>(item: T) =>
  z
    .union([item, z.array(item)])
    .transform((v) => (Array.isArray(v) ? v : [v]))
    .optional()
    .catch(undefined);

/**
 * `/search?q=…&tab=…` and its filters (spec 0032 §5.4): in the address, so a search can be
 * shared with a teammate, who sees only what they may see. Checked again by the page.
 */
export const searchParams = z.object({
  q: z.string().max(500).optional().catch(undefined),
  tab: z.enum(KINDS).optional().catch(undefined),
  range: z.enum(RANGES).optional().catch(undefined),
  inbox: list(z.string().uuid()),
  from: z.enum(SENDERS).optional().catch(undefined),
  status: list(z.enum(STATUSES)),
});

export type SearchParams = z.infer<typeof searchParams>;

/** The search screen, under the company-guarded layout app/ passes in. */
export function createSearchRoutes(parent: AnyRoute) {
  return [
    createRoute({
      getParentRoute: () => parent,
      path: '/search',
      validateSearch: (search: Record<string, unknown>) => searchParams.parse(search),
      component: lazyRouteComponent(() => import('./pages/search-page'), 'SearchPage'),
    }),
  ] as const;
}
