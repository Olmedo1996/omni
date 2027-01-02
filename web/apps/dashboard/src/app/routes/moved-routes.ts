import { createRoute, redirect } from '@tanstack/react-router';

import { MOVED, movedTo } from '@/shared/routing/moved';

import { rootRoute } from './root-route';

/**
 * The old addresses of the pages that changed section (spec 0087): each one, and what is under
 * it, sends to the new address with the same query, replacing the history entry.
 */
export const movedRoutes = MOVED.flatMap(([from]) =>
  [from, `${from}/$`].map((path) =>
    createRoute({
      getParentRoute: () => rootRoute,
      path,
      beforeLoad: ({ location }) => {
        throw redirect({ href: `${movedTo(location.pathname) ?? '/'}${location.searchStr}`, replace: true });
      },
    }),
  ),
);
