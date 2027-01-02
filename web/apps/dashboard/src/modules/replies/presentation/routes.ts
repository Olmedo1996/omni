import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** Settings → Replies and Macros (spec 0024 §9), under the company-guarded layout app/ passes in. */
export function createRepliesRoutes(parent: AnyRoute) {
  const replies = createRoute({
    getParentRoute: () => parent,
    path: '/automation/replies',
    component: lazyRouteComponent(() => import('./pages/replies-page'), 'RepliesPage'),
  });
  const macros = createRoute({
    getParentRoute: () => parent,
    path: '/automation/macros',
    component: lazyRouteComponent(() => import('./pages/macros-page'), 'MacrosPage'),
  });
  return [replies, macros] as const;
}
