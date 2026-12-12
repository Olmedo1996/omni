import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/**
 * Route tree of the contacts module (spec 0007 §8). `parent` is the company-guarded layout that
 * app/ passes in: every page needs an active company.
 */
export function createContactsRoutes(parent: AnyRoute) {
  const list = createRoute({
    getParentRoute: () => parent,
    path: '/contacts',
    component: lazyRouteComponent(() => import('./pages/contacts-page'), 'ContactsPage'),
  });
  const detail = createRoute({
    getParentRoute: () => parent,
    path: '/contacts/$contactId',
    component: lazyRouteComponent(() => import('./pages/contact-page'), 'ContactPage'),
  });
  return [list, detail] as const;
}
