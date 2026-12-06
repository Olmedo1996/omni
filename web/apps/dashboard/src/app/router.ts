import { createRouter } from '@tanstack/react-router';
import { routeTree } from './routes';
import type { RouterContext } from './routes/root-route';

export function createAppRouter(context: RouterContext) {
  return createRouter({
    routeTree,
    context,
    defaultPreload: 'intent',
    // ADR-0023: navigations use View Transitions from the start.
    defaultViewTransition: true,
  });
}

declare module '@tanstack/react-router' {
  interface Register {
    router: ReturnType<typeof createAppRouter>;
  }
}
