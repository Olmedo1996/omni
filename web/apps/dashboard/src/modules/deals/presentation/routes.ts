import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** The board of the sales pipeline (spec 0060) and its settings, under the company-guarded layout. */
export function createDealsRoutes(parent: AnyRoute) {
  const component = lazyRouteComponent(() => import('./pages/pipeline-page'), 'PipelinePage');
  const board = createRoute({ getParentRoute: () => parent, path: '/pipeline', component });
  const one = createRoute({ getParentRoute: () => parent, path: '/pipeline/$pipelineId', component });
  const settings = createRoute({
    getParentRoute: () => parent,
    path: '/settings/pipelines',
    component: lazyRouteComponent(() => import('./pages/pipelines-settings-page'), 'PipelinesSettingsPage'),
  });
  return [board, one, settings] as const;
}
