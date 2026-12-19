// Public API of the notifications module (spec 0030): app/ and other modules import only from here.
export { NotificationBellSlot } from './presentation/lazy-parts';
export { createNotificationsRoutes } from './presentation/routes';

/** The query key every notice query hangs from: the inbox's realtime makes it stale. */
export const NOTIFICATIONS_QUERY_KEY = ['notifications'] as const;
