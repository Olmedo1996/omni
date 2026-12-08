// Centred layout without menu (spec 0006 §9): access pages and /welcome.
import { Outlet } from '@tanstack/react-router';
import type { ReactNode } from 'react';

import { LocaleSwitcherSlot, LogoutButtonSlot, ThemeSwitcherSlot } from '@/modules/identity';

export function PublicLayout({ actions }: { actions?: ReactNode }) {
  return (
    <div className="flex min-h-svh flex-col">
      <header className="flex items-center justify-between gap-2 p-4">
        <span className="text-base font-semibold">omni</span>
        <div className="flex items-center gap-1">
          <LocaleSwitcherSlot />
          <ThemeSwitcherSlot />
          {actions}
        </div>
      </header>
      {/* Taller controls on the access pages (docs/design/tokens.md §3). */}
      <main className="mx-auto w-full max-w-sm flex-1 px-4 py-8 **:data-[slot=button]:h-10 **:data-[slot=input]:h-10">
        <Outlet />
      </main>
    </div>
  );
}

/** The same, for the pages behind the guard that have no menu: they can log out. */
export function CentredLayout() {
  return <PublicLayout actions={<LogoutButtonSlot />} />;
}
