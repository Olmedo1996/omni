// Public API of the identity module: app/ and other modules import only from here.
export { UnauthenticatedError } from './domain/errors';
export type { User } from './domain/user';
export { CURRENT_USER_QUERY_KEY, currentUserQueryOptions } from './presentation/hooks/queries/use-current-user';
export { createIdentityRoutes } from './presentation/routes';
