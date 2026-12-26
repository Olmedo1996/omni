import { type ComponentProps, lazy, Suspense } from 'react';

// The pieces other modules render. The router imports this module's index from the entry, so a
// static export would put them in the initial load (ADR-0023): they load when first shown.

const Panel = lazy(() => import('./pages/conversation-reminders').then((m) => ({ default: m.ConversationReminders })));

export function ConversationReminders(props: ComponentProps<typeof Panel>) {
  return (
    <Suspense fallback={null}>
      <Panel {...props} />
    </Suspense>
  );
}
