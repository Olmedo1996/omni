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

// The conditions editor of rules for the Condition block of flows (spec 0063): only the builder,
// itself a lazy page, shows it.
const Conditions = lazy(() =>
  import('./components/condition-editor').then((m) => ({ default: m.FlowConditionsEditor })),
);

export function FlowConditionsEditor(props: ComponentProps<typeof Conditions>) {
  return (
    <Suspense fallback={null}>
      <Conditions {...props} />
    </Suspense>
  );
}
