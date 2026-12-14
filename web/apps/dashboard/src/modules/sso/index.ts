// Public API of the sso module (spec 0022): app/ and other modules import only from here.
export { isOwnSignInUrl } from './domain/sso';
export { SsoLinksSection } from './presentation/pages/sso-links-section';
export { createSsoRoutes } from './presentation/routes';
