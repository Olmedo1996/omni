import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** Settings → Knowledge (spec 0041 §9), under the company-guarded layout app/ passes in. */
export function createKnowledgeRoutes(parent: AnyRoute) {
  const page = createRoute({
    getParentRoute: () => parent,
    path: '/settings/knowledge',
    component: lazyRouteComponent(() => import('./pages/knowledge-page'), 'KnowledgePage'),
  });
  return [page] as const;
}
