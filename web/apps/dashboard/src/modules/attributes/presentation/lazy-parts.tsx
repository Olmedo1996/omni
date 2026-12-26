import { type ComponentProps, lazy, Suspense } from 'react';

// The pieces other modules render. The router imports this module's index from the entry, so a
// static export would put them in the initial load (ADR-0023): they load when first shown.

const Section = lazy(() => import('./pages/attributes-section').then((m) => ({ default: m.AttributesSection })));
const Bar = lazy(() => import('./pages/list-filter-bar').then((m) => ({ default: m.ListFilterBar })));
const Nav = lazy(() => import('./pages/views-nav-slot').then((m) => ({ default: m.ViewsNavSlot })));
const Resolve = lazy(() => import('./pages/resolve-dialog').then((m) => ({ default: m.ResolveDialog })));
const Views = lazy(() => import('./pages/list-views').then((m) => ({ default: m.ListViews })));

export function AttributesSection(props: ComponentProps<typeof Section>) {
  return (
    <Suspense fallback={null}>
      <Section {...props} />
    </Suspense>
  );
}

export function ListFilterBar(props: ComponentProps<typeof Bar>) {
  return (
    <Suspense fallback={null}>
      <Bar {...props} />
    </Suspense>
  );
}

export function ViewsNavSlot() {
  return (
    <Suspense fallback={null}>
      <Nav />
    </Suspense>
  );
}

export function ListViews(props: ComponentProps<typeof Views>) {
  return (
    <Suspense fallback={null}>
      <Views {...props} />
    </Suspense>
  );
}

/** «Completa para resolver» (spec 0053): asks for the attributes required to resolve. */
export function ResolveDialog(props: ComponentProps<typeof Resolve>) {
  return (
    <Suspense fallback={null}>
      <Resolve {...props} />
    </Suspense>
  );
}
