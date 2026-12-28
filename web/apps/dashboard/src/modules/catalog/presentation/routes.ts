import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** Settings → Ventas → Catálogo (spec 0067), under the company-guarded layout. */
export function createCatalogRoutes(parent: AnyRoute) {
  const settings = createRoute({
    getParentRoute: () => parent,
    path: '/settings/catalog',
    component: lazyRouteComponent(() => import('./pages/catalog-settings-page'), 'CatalogSettingsPage'),
  });
  return [settings] as const;
}
