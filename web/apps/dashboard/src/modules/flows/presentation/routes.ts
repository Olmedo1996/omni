import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** The builder of a flow (spec 0063 §9), under the company-guarded layout app/ passes in. */
export function createFlowsRoutes(parent: AnyRoute) {
  return [
    createRoute({
      getParentRoute: () => parent,
      path: '/settings/automations/flows/$flowId',
      component: lazyRouteComponent(() => import('./pages/flow-builder-page'), 'FlowBuilderPage'),
    }),
  ] as const;
}
