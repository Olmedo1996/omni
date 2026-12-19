import { lazy, Suspense } from 'react';

// The bell loads after the first screen (ADR-0023: the initial load is at its budget). Until then
// the sidebar shows nothing in its place.
const Bell = lazy(() => import('./pages/notification-bell-slot').then((m) => ({ default: m.NotificationBellSlot })));

export function NotificationBellSlot() {
  return (
    <Suspense fallback={null}>
      <Bell />
    </Suspense>
  );
}
