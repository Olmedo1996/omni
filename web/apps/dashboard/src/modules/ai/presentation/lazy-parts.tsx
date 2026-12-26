import { type ComponentProps, lazy, Suspense } from 'react';

// The pieces other modules render. The router imports this module's index from the entry, so a
// static export would put them in the initial load (ADR-0023): they load when first shown.

const Menu = lazy(() => import('./pages/composer-ai-menu').then((m) => ({ default: m.ComposerAiMenu })));
const Summary = lazy(() => import('./pages/summary-button').then((m) => ({ default: m.SummaryButton })));
const Copilot = lazy(() => import('./pages/copilot-panel').then((m) => ({ default: m.CopilotPanel })));
const Faq = lazy(() => import('./pages/faq-button').then((m) => ({ default: m.FaqButton })));
const Reading = lazy(() => import('./pages/file-reading').then((m) => ({ default: m.FileReading })));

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

/** The copilot of a conversation (spec 0041), in the frame the panel draws; nothing without the AI. */
export function ConversationCopilot(props: ComponentProps<typeof Copilot>) {
  return (
    <Suspense fallback={null}>
      <Copilot {...props} />
    </Suspense>
  );
}

/** «Crear FAQ con IA» of a resolved conversation (spec 0041). */
export function ConversationFaqButton(props: ComponentProps<typeof Faq>) {
  return (
    <Suspense fallback={null}>
      <Faq {...props} />
    </Suspense>
  );
}

/** What the AI read from an audio or an image of the thread (spec 0054). */
export function FileReading(props: ComponentProps<typeof Reading>) {
  return (
    <Suspense fallback={null}>
      <Reading {...props} />
    </Suspense>
  );
}
