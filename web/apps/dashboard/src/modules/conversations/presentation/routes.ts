import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { z } from 'zod';

import { listSearch } from '@/shared/routing/list-search';

/** `?team=mine|none|<id>`: the team view of the inbox (spec 0019). Checked again by the page. */
const inboxSearch = z.object({
  team: z.string().max(64).optional().catch(undefined),
  // A message to bring into view and mark, from a search result (spec 0032 §4).
  msg: z.string().uuid().optional().catch(undefined),
  ...listSearch,
});

/** `/` and `/c/$conversationId`, the inbox, under the parent app/ chooses (the company guard). */
export function createConversationsRoutes(parent: AnyRoute) {
  const component = lazyRouteComponent(() => import('./pages/inbox-page'), 'InboxPage');
  const validateSearch = (search: Record<string, unknown>) => inboxSearch.parse(search);
  return [
    createRoute({ getParentRoute: () => parent, path: '/', component, validateSearch }),
    createRoute({ getParentRoute: () => parent, path: '/c/$conversationId', component, validateSearch }),
  ] as const;
}
