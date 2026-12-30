import { type ComponentProps, lazy, Suspense } from 'react';

// The pieces other modules render, loaded when first shown so they stay out of the initial
// load (ADR-0023).
const Dock = lazy(() => import('./pages/call-dock').then((m) => ({ default: m.CallDock })));
const Settings = lazy(() => import('./pages/inbox-call-settings').then((m) => ({ default: m.InboxCallSettings })));
const CallButton = lazy(() => import('./pages/call-button').then((m) => ({ default: m.ConversationCallButton })));
const Availability = lazy(() =>
  import('./pages/call-availability-entry').then((m) => ({ default: m.CallAvailabilityEntry })),
);

/** The call window: app/ mounts it once for a person in a company. */
export function CallDockSlot() {
  return (
    <Suspense fallback={null}>
      <Dock />
    </Suspense>
  );
}

export function InboxCallSettings(props: ComponentProps<typeof Settings>) {
  return (
    <Suspense fallback={null}>
      <Settings {...props} />
    </Suspense>
  );
}

/** «Recibir llamadas», for the person's menu. */
export function CallAvailabilityEntry() {
  return (
    <Suspense fallback={null}>
      <Availability />
    </Suspense>
  );
}

/** «Llamar» in the header of a WhatsApp conversation (spec 0069 §9). */
export function ConversationCallButton(props: ComponentProps<typeof CallButton>) {
  return (
    <Suspense fallback={null}>
      <CallButton {...props} />
    </Suspense>
  );
}
