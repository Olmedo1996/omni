import { type ComponentProps, lazy, Suspense } from 'react';

// The pieces other modules render, loaded when first shown so they stay out of the initial
// load (ADR-0023).
const Section = lazy(() => import('./pages/deals-section').then((m) => ({ default: m.DealsSection })));

export function DealsSection(props: ComponentProps<typeof Section>) {
  return (
    <Suspense fallback={null}>
      <Section {...props} />
    </Suspense>
  );
}
