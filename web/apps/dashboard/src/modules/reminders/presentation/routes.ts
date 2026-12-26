import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** «Mis recordatorios» (spec 0052 §9), under the company-guarded layout app/ passes in. */
export function createRemindersRoutes(parent: AnyRoute) {
  return [
    createRoute({
      getParentRoute: () => parent,
      path: '/reminders',
      component: lazyRouteComponent(() => import('./pages/my-reminders-page'), 'MyRemindersPage'),
    }),
  ] as const;
}
