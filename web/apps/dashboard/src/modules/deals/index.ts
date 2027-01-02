// Public API of the deals module (spec 0060): app/ and other modules import only from here.

// Spec 0077: the automation rules name the stages a deal moves to.
export { usePipelines } from './presentation/hooks/queries';
export { DealsSection } from './presentation/lazy-parts';
export { createDealsRoutes } from './presentation/routes';

/** The query key every deals query hangs from: the deals.changed realtime event makes it stale. */
export const DEALS_QUERY_KEY = ['deals'] as const;
