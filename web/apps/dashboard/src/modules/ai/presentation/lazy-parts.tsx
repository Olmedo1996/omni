import { type ComponentProps, lazy, Suspense } from 'react';

// The pieces other modules render. The router imports this module's index from the entry, so a
// static export would put them in the initial load (ADR-0023): they load when first shown.

const Menu = lazy(() => import('./pages/composer-ai-menu').then((m) => ({ default: m.ComposerAiMenu })));
const Summary = lazy(() => import('./pages/summary-button').then((m) => ({ default: m.SummaryButton })));

export function ComposerAiMenu(props: ComponentProps<typeof Menu>) {
  return (
    <Suspense fallback={null}>
      <Menu {...props} />
    </Suspense>
  );
}

export function ConversationSummaryButton(props: ComponentProps<typeof Summary>) {
  return (
    <Suspense fallback={null}>
      <Summary {...props} />
    </Suspense>
  );
}
