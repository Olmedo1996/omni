import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** Settings → Notifications (spec 0030 §9), under the company-guarded layout app/ passes in. */
export function createNotificationsRoutes(parent: AnyRoute) {
  return [
    createRoute({
      getParentRoute: () => parent,
      path: '/settings/notifications',
      component: lazyRouteComponent(() => import('./pages/notification-settings-page'), 'NotificationSettingsPage'),
    }),
  ] as const;
}
