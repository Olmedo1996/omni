import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** The survey's public page (spec 0042 §6), under the layout without session that app/ passes in. */
export function createCsatRoutes({ publicLayout }: { publicLayout: AnyRoute }) {
  const survey = createRoute({
    getParentRoute: () => publicLayout,
    path: '/survey/$token',
    component: lazyRouteComponent(() => import('./pages/survey-page'), 'SurveyPage'),
  });
  return { public: [survey] as const };
}
