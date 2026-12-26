// Public API of the attributes module (spec 0038): app/ and other modules import only from here.
// Only types, query keys and lazy pieces: the filter's code loads with the screens that use it.
export type { AttributeValues } from './domain/attribute';
export { ATTRIBUTES_KEY, VIEWS_KEY } from './presentation/hooks/keys';
export { AttributesSection, ListFilterBar, ListViews, ResolveDialog, ViewsNavSlot } from './presentation/lazy-parts';
export type { ListAddress } from './presentation/pages/list-filter-bar';
export { createAttributesRoutes } from './presentation/routes';
export type { Choice, Choices } from './presentation/view-models/filter-labels';
