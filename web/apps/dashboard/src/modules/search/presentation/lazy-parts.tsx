import { type ComponentProps, lazy, Suspense } from 'react';

// The menu's search box (spec 0087): it loads the first time it opens (ADR-0023).
const Palette = lazy(() => import('./pages/command-palette').then((m) => ({ default: m.CommandPalette })));

export function CommandPaletteSlot(props: ComponentProps<typeof Palette>) {
  if (!props.open) return null;
  return (
    <Suspense fallback={null}>
      <Palette {...props} />
    </Suspense>
  );
}
