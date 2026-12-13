import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** `/` and `/c/$conversationId`, the inbox, under the parent app/ chooses (the company guard). */
export function createConversationsRoutes(parent: AnyRoute) {
  const component = lazyRouteComponent(() => import('./pages/inbox-page'), 'InboxPage');
  return [
    createRoute({ getParentRoute: () => parent, path: '/', component }),
    createRoute({ getParentRoute: () => parent, path: '/c/$conversationId', component }),
  ] as const;
}
