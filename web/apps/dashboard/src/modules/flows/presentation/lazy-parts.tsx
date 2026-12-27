import { lazy, Suspense } from 'react';

// The pieces other modules render, loaded when first shown so they stay out of the initial
// load (ADR-0023).
const Tab = lazy(() => import('./pages/flows-tab').then((m) => ({ default: m.FlowsTab })));

/** The Flows tab of Automations (spec 0063). */
export function FlowsTab() {
  return (
    <Suspense fallback={null}>
      <Tab />
    </Suspense>
  );
}
