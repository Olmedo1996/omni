import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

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
    component: lazyRouteComponent(() => import('./pages/create-inbox-page'), 'CreateInboxPage'),
  });
  const detail = createRoute({
    getParentRoute: () => parent,
    path: '/settings/inboxes/$inboxId',
    component: lazyRouteComponent(() => import('./pages/inbox-detail-page'), 'InboxDetailPage'),
  });
  return [list, create, detail] as const;
}
