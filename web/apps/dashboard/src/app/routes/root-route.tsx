import type { QueryClient } from '@tanstack/react-query';
import { createRootRouteWithContext, Outlet } from '@tanstack/react-router';

import type { Container } from '@/shared/di/container';

/** Typed context for loaders and beforeLoad: the composition root reaches routes this way. */
export interface RouterContext {
  container: Container;
  queryClient: QueryClient;
}

export const rootRoute = createRootRouteWithContext<RouterContext>()({
  component: () => (
    <main>
      <Outlet />
    </main>
  ),
});
