import { type ComponentProps, lazy, Suspense } from 'react';

// The pieces other modules render, loaded when first shown so they stay out of the initial
// load (ADR-0023).
const Consent = lazy(() => import('./pages/consent-section').then((m) => ({ default: m.ConsentSection })));

export function ConsentSection(props: ComponentProps<typeof Consent>) {
  return (
    <Suspense fallback={null}>
      <Consent {...props} />
    </Suspense>
  );
}
