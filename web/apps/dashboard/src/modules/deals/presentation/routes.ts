import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** The board of the sales pipeline (spec 0060), its report (spec 0073) and its settings, under the company-guarded layout. */
export function createDealsRoutes(parent: AnyRoute) {
  const component = lazyRouteComponent(() => import('./pages/pipeline-page'), 'PipelinePage');
  const board = createRoute({ getParentRoute: () => parent, path: '/sales/pipeline', component });
  const one = createRoute({ getParentRoute: () => parent, path: '/sales/pipeline/$pipelineId', component });
  const report = lazyRouteComponent(() => import('./pages/pipeline-report-page'), 'PipelineReportPage');
  const boardReport = createRoute({ getParentRoute: () => parent, path: '/sales/pipeline/report', component: report });
  const oneReport = createRoute({
    getParentRoute: () => parent,
    path: '/sales/pipeline/$pipelineId/report',
    component: report,
  });
  const settings = createRoute({
    getParentRoute: () => parent,
    path: '/sales/pipelines',
    component: lazyRouteComponent(() => import('./pages/pipelines-settings-page'), 'PipelinesSettingsPage'),
  });
  return [board, one, boardReport, oneReport, settings] as const;
}
