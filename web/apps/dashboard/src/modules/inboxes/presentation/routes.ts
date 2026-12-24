import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { z } from 'zod';

/** Where the mailbox sign-in sends the browser back (spec 0044): the outcome in the query. */
const oauthSearch = z.object({
  channel: z.string().max(40).optional().catch(undefined),
  oauth_error: z.string().max(40).optional().catch(undefined),
  connected: z.coerce.string().max(4).optional().catch(undefined),
  reconnected: z.coerce.string().max(4).optional().catch(undefined),
});

/**
 * Route tree of the inboxes module (spec 0008 §9). `parent` is the company-guarded layout that
 * app/ passes in: every page needs an active company.
 */
export function createInboxesRoutes(parent: AnyRoute) {
  const list = createRoute({
    getParentRoute: () => parent,
    path: '/settings/inboxes',
    component: lazyRouteComponent(() => import('./pages/inboxes-page'), 'InboxesPage'),
  });
  // Declared before `$inboxId`; the router also prefers the static segment.
  const create = createRoute({
    getParentRoute: () => parent,
    path: '/settings/inboxes/new',
    validateSearch: (search: Record<string, unknown>) => oauthSearch.parse(search),
    component: lazyRouteComponent(() => import('./pages/create-inbox-page'), 'CreateInboxPage'),
  });
  const detail = createRoute({
    getParentRoute: () => parent,
    path: '/settings/inboxes/$inboxId',
    validateSearch: (search: Record<string, unknown>) => oauthSearch.parse(search),
    component: lazyRouteComponent(() => import('./pages/inbox-detail-page'), 'InboxDetailPage'),
  });
  return [list, create, detail] as const;
}
