import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** Campaigns (spec 0059) and their words in Settings, under the company-guarded layout. */
export function createCampaignsRoutes(parent: AnyRoute) {
  const list = createRoute({
    getParentRoute: () => parent,
    path: '/campaigns',
    component: lazyRouteComponent(() => import('./pages/campaigns-page'), 'CampaignsPage'),
  });
  const create = createRoute({
    getParentRoute: () => parent,
    path: '/campaigns/new',
    component: lazyRouteComponent(() => import('./pages/campaign-editor-page'), 'CampaignEditorPage'),
  });
  const detail = createRoute({
    getParentRoute: () => parent,
    path: '/campaigns/$campaignId',
    component: lazyRouteComponent(() => import('./pages/campaign-page'), 'CampaignPage'),
  });
  const edit = createRoute({
    getParentRoute: () => parent,
    path: '/campaigns/$campaignId/edit',
    component: lazyRouteComponent(() => import('./pages/campaign-editor-page'), 'CampaignEditorPage'),
  });
  const words = createRoute({
    getParentRoute: () => parent,
    path: '/settings/consent',
    component: lazyRouteComponent(() => import('./pages/consent-settings-page'), 'ConsentSettingsPage'),
  });
  return [list, create, detail, edit, words] as const;
}
