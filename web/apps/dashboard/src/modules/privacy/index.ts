// Public API of the sensitive data module (spec 0066): app/ and other modules import only from here.
export { redactionLabel } from './domain/privacy';
export { RedactedMark } from './presentation/components/redacted-mark';
export { useKindsText } from './presentation/pages/found-kinds';
export { createPrivacyRoutes } from './presentation/routes';
