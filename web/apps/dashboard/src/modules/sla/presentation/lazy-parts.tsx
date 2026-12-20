import { type ComponentProps, lazy, Suspense } from 'react';

// The pieces other modules render. The router imports this module's index from the entry, so a
// static export would put them in the initial load (ADR-0023): they load when first shown.

const Menu = lazy(() => import('./pages/conversation-sla-menu').then((m) => ({ default: m.ConversationSlaMenu })));
const Report = lazy(() => import('./pages/sla-report').then((m) => ({ default: m.SlaReport })));

export function ConversationSlaMenu(props: ComponentProps<typeof Menu>) {
  return (
    <Suspense fallback={null}>
      <Menu {...props} />
    </Suspense>
  );
}

export function SlaReport(props: ComponentProps<typeof Report>) {
  return (
    <Suspense fallback={null}>
      <Report {...props} />
    </Suspense>
  );
}
