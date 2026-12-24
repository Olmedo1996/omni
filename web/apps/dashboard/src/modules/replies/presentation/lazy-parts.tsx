import { type ComponentProps, lazy, Suspense } from 'react';

// The pieces of the inbox that other modules render. The router imports this module's index from
// the entry, so a static export would put them in the initial load (ADR-0023): they load with
// the first conversation instead, and render nothing until then.

const Menu = lazy(() => import('./pages/composer-reply-menu').then((m) => ({ default: m.ComposerReplyMenu })));
const Macros = lazy(() => import('./pages/conversation-macros').then((m) => ({ default: m.ConversationMacros })));
const SaveReply = lazy(() => import('./pages/save-reply-dialog').then((m) => ({ default: m.SaveReplyDialog })));
const Preview = lazy(() => import('./pages/macro-preview-dialog').then((m) => ({ default: m.MacroPreviewDialog })));

export function ComposerReplyMenu(props: ComponentProps<typeof Menu>) {
  return (
    <Suspense fallback={null}>
      <Menu {...props} />
    </Suspense>
  );
}

export function ConversationMacros(props: ComponentProps<typeof Macros>) {
  return (
    <Suspense fallback={null}>
      <Macros {...props} />
    </Suspense>
  );
}

export function MacroPreviewDialog(props: ComponentProps<typeof Preview>) {
  return (
    <Suspense fallback={null}>
      <Preview {...props} />
    </Suspense>
  );
}

export function SaveReplyDialog(props: ComponentProps<typeof SaveReply>) {
  return (
    <Suspense fallback={null}>
      <SaveReply {...props} />
    </Suspense>
  );
}
