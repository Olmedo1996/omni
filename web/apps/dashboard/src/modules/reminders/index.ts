// Public API of the reminders module (spec 0052): app/ and other modules import only from here.
export { ConversationReminders } from './presentation/lazy-parts';
export { createRemindersRoutes } from './presentation/routes';

/** The query key every reminder query hangs from: the notices' realtime event makes it stale. */
export const REMINDERS_QUERY_KEY = ['reminders'] as const;
