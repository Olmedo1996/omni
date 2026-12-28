// Public API of the sensitive data module (spec 0066): app/ and other modules import only from here.
export { redactionLabel } from './domain/privacy';
export { useKindsText } from './presentation/components/kinds-text';
export { RedactedMark } from './presentation/components/redacted-mark';
export { RedactMessageDialog } from './presentation/lazy-parts';
export type { RedactChoice } from './presentation/pages/redact-dialog';
export { createPrivacyRoutes } from './presentation/routes';
