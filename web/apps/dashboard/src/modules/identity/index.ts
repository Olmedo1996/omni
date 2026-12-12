// Public API of the identity module: app/ and other modules import only from here.
export { UnauthenticatedError } from './domain/errors';
export type { User } from './domain/user';
export { LOCALE_MUTATION_KEY } from './presentation/hooks/mutations/use-change-locale';
export {
  CURRENT_USER_QUERY_KEY,
  currentUserQueryOptions,
  useCurrentUser,
} from './presentation/hooks/queries/use-current-user';
export { LocaleSwitcherSlot } from './presentation/pages/locale-switcher-slot';
export { LogoutButtonSlot } from './presentation/pages/logout-button-slot';
export { ThemeSwitcherSlot } from './presentation/pages/theme-switcher-slot';
export { UserMenuSlot } from './presentation/pages/user-menu-slot';
export { createIdentityRoutes } from './presentation/routes';
