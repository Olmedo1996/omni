// Public API of the contacts module: app/ and other modules import only from here.

export { displayName as contactDisplayName } from './domain/contact';
export { CONTACTS_KEY, useContact, useContactSearch } from './presentation/hooks/queries';
export { MemoriesSection } from './presentation/lazy-parts';
export { createContactsRoutes } from './presentation/routes';
