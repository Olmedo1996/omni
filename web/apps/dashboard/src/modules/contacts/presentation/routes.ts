import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { z } from 'zod';

import { listSearch } from '@/shared/routing/list-search';

/** `?filter=` and `?view=` of the list (spec 0038). */
const contactsSearch = z.object(listSearch);

/**
 * Route tree of the contacts module (spec 0007 §8). `parent` is the company-guarded layout that
 * app/ passes in: every page needs an active company.
 */
export function createContactsRoutes(parent: AnyRoute) {
  const list = createRoute({
    getParentRoute: () => parent,
    path: '/contacts',
    component: lazyRouteComponent(() => import('./pages/contacts-page'), 'ContactsPage'),
    validateSearch: (search: Record<string, unknown>) => contactsSearch.parse(search),
  });
  // Spec 0065: before the detail route, which would take "duplicates" as an id.
  const duplicates = createRoute({
    getParentRoute: () => parent,
    path: '/contacts/duplicates',
    component: lazyRouteComponent(() => import('./pages/duplicates-page'), 'DuplicatesPage'),
  });
  const detail = createRoute({
    getParentRoute: () => parent,
    path: '/contacts/$contactId',
    component: lazyRouteComponent(() => import('./pages/contact-page'), 'ContactPage'),
  });
  return [list, duplicates, detail] as const;
}
