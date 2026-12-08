import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** `/`, the inbox, under the parent app/ chooses (the company guard). */
export function createConversationsRoutes(parent: AnyRoute) {
  return [
    createRoute({
      getParentRoute: () => parent,
      path: '/',
      component: lazyRouteComponent(() => import('./pages/inbox-page'), 'InboxPage'),
    }),
  ] as const;
}
