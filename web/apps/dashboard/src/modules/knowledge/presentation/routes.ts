import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** Settings → Knowledge (spec 0041 §9), under the company-guarded layout app/ passes in. */
export function createKnowledgeRoutes(parent: AnyRoute) {
  const page = createRoute({
    getParentRoute: () => parent,
    path: '/automation/knowledge',
    component: lazyRouteComponent(() => import('./pages/knowledge-page'), 'KnowledgePage'),
  });
  const help = createRoute({
    getParentRoute: () => parent,
    path: '/automation/knowledge/help-center',
    component: lazyRouteComponent(() => import('./pages/help-center-page'), 'HelpCenterPage'),
  });
  return [page, help] as const;
}
