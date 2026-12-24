import { type ComponentProps, lazy, Suspense } from 'react';

// The pieces other modules render. The router imports this module's index from the entry, so a
// static export would put them in the initial load (ADR-0023): they load when first shown.

const Settings = lazy(() => import('./pages/inbox-csat-settings').then((m) => ({ default: m.InboxCsatSettings })));
const Report = lazy(() => import('./pages/csat-report').then((m) => ({ default: m.CsatReport })));
const Mine = lazy(() => import('./pages/my-csat').then((m) => ({ default: m.MyCsat })));
const Panel = lazy(() => import('./pages/conversation-csat').then((m) => ({ default: m.ConversationCsat })));

export function InboxCsatSettings(props: ComponentProps<typeof Settings>) {
  return (
    <Suspense fallback={null}>
      <Settings {...props} />
    </Suspense>
  );
}

export function CsatReport(props: ComponentProps<typeof Report>) {
  return (
    <Suspense fallback={null}>
      <Report {...props} />
    </Suspense>
  );
}

export function MyCsat(props: ComponentProps<typeof Mine>) {
  return (
    <Suspense fallback={null}>
      <Mine {...props} />
    </Suspense>
  );
}

export function ConversationCsat(props: ComponentProps<typeof Panel>) {
  return (
    <Suspense fallback={null}>
      <Panel {...props} />
    </Suspense>
  );
}
