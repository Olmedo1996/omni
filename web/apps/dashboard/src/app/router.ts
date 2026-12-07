import { createRouter, type RouterHistory } from '@tanstack/react-router';
import { routeTree } from './routes';
import type { RouterContext } from './routes/root-route';

/** `history` is for tests (memory history); the app uses the browser's. */
export function createAppRouter(context: RouterContext, history?: RouterHistory) {
  return createRouter({
    routeTree,
    context,
    history,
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
