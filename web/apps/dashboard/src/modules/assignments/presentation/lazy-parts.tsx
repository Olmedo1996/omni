import { type ComponentProps, lazy, Suspense } from 'react';

// The queue screen that the inboxes module renders. The user menu imports this module's index
// from the entry, so a static export would put the queue in the initial load (ADR-0023): it loads
// with the inbox's assignment tab instead, and renders nothing until then.

const Queue = lazy(() => import('./pages/assignment-queue').then((m) => ({ default: m.AssignmentQueueSection })));

export function AssignmentQueueSection(props: ComponentProps<typeof Queue>) {
  return (
    <Suspense fallback={null}>
      <Queue {...props} />
    </Suspense>
  );
}
