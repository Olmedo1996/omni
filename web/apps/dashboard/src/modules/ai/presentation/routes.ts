import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** Settings → AI (spec 0040 §9), under the company-guarded layout app/ passes in. */
export function createAiRoutes(parent: AnyRoute) {
  const settings = createRoute({
    getParentRoute: () => parent,
    path: '/automation/ai',
    component: lazyRouteComponent(() => import('./pages/ai-settings-page'), 'AiSettingsPage'),
  });
  return [settings] as const;
}
