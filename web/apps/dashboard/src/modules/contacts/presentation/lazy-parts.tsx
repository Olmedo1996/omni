import { type ComponentProps, lazy, Suspense } from 'react';

// The pieces other modules render, loaded when first shown so they stay out of the initial
// load (ADR-0023).
const Memories = lazy(() => import('./pages/memories-section').then((m) => ({ default: m.MemoriesSection })));

export function MemoriesSection(props: ComponentProps<typeof Memories>) {
  return (
    <Suspense fallback={null}>
      <Memories {...props} />
    </Suspense>
  );
}
