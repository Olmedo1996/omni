import { type ComponentProps, lazy, Suspense } from 'react';

// The tab of an inbox that this module draws. A static export would put it in the initial load
// (ADR-0023): it loads when an admin opens the tab.
const Replies = lazy(() => import('./pages/inbox-auto-replies').then((m) => ({ default: m.InboxAutoReplies })));

export function InboxAutoReplies(props: ComponentProps<typeof Replies>) {
  return (
    <Suspense fallback={null}>
      <Replies {...props} />
    </Suspense>
  );
}
