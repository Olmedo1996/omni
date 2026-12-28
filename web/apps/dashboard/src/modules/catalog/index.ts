// Public API of the catalog module (spec 0067): app/ and other modules import only from here.
export { OrdersSection } from './presentation/lazy-parts';
export { createCatalogRoutes } from './presentation/routes';

/** The query key every catalog and orders query hangs from: a conversation change makes its orders stale. */
export const CATALOG_QUERY_KEY = ['catalog'] as const;
