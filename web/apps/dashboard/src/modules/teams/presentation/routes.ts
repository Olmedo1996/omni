import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** Settings → Teams (spec 0019 §8), under the company-guarded layout app/ passes in. */
export function createTeamsRoutes(parent: AnyRoute) {
  const list = createRoute({
    getParentRoute: () => parent,
    path: '/settings/teams',
    component: lazyRouteComponent(() => import('./pages/teams-page'), 'TeamsPage'),
  });
  const detail = createRoute({
    getParentRoute: () => parent,
    path: '/settings/teams/$teamId',
    component: lazyRouteComponent(() => import('./pages/team-detail-page'), 'TeamDetailPage'),
  });
  return [list, detail] as const;
}
