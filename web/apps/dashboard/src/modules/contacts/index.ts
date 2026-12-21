// Public API of the contacts module: app/ and other modules import only from here.

export { displayName as contactDisplayName } from './domain/contact';
export { CONTACTS_KEY, useContact } from './presentation/hooks/queries';
export { createContactsRoutes } from './presentation/routes';
