// Public API of the calls module (spec 0069): app/ and other modules import only from here.

export { CALL_REASONS, type CallReason, formatDuration } from './domain/calls';
export {
  CallAvailabilityEntry,
  CallDockSlot,
  ConversationCallButton,
  InboxCallSettings,
} from './presentation/lazy-parts';
export { createCallsRoutes } from './presentation/routes';

/** The query key every calls query hangs from: a calls.changed event makes it stale. */
export const CALLS_QUERY_KEY = ['calls'] as const;
