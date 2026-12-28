import { type ComponentProps, lazy, Suspense } from 'react';

// What the inbox renders of this module (spec 0066 §4.5). The router imports the index from the
// entry, so the dialog loads the first time it opens (ADR-0023), not with the initial bundle.

const Redact = lazy(() => import('./pages/redact-dialog').then((m) => ({ default: m.RedactMessageDialog })));

export function RedactMessageDialog(props: ComponentProps<typeof Redact>) {
  if (!props.open) return null;
  return (
    <Suspense fallback={null}>
      <Redact {...props} />
    </Suspense>
  );
}
