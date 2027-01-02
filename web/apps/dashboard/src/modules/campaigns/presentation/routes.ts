import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';

/** Campaigns (spec 0059) and their words in Settings, under the company-guarded layout. */
export function createCampaignsRoutes(parent: AnyRoute) {
  const list = createRoute({
    getParentRoute: () => parent,
    path: '/sales/campaigns',
    component: lazyRouteComponent(() => import('./pages/campaigns-page'), 'CampaignsPage'),
  });
  const create = createRoute({
    getParentRoute: () => parent,
    path: '/sales/campaigns/new',
    component: lazyRouteComponent(() => import('./pages/campaign-editor-page'), 'CampaignEditorPage'),
  });
  const detail = createRoute({
    getParentRoute: () => parent,
    path: '/sales/campaigns/$campaignId',
    component: lazyRouteComponent(() => import('./pages/campaign-page'), 'CampaignPage'),
  });
  const edit = createRoute({
    getParentRoute: () => parent,
    path: '/sales/campaigns/$campaignId/edit',
    component: lazyRouteComponent(() => import('./pages/campaign-editor-page'), 'CampaignEditorPage'),
  });
  const words = createRoute({
    getParentRoute: () => parent,
    path: '/sales/consent',
    component: lazyRouteComponent(() => import('./pages/consent-settings-page'), 'ConsentSettingsPage'),
  });
  return [list, create, detail, edit, words] as const;
}

/** The page an unsubscribe link of a campaign mail opens, under the layout without session. */
export function createCampaignsPublicRoutes({ publicLayout }: { publicLayout: AnyRoute }) {
  const unsubscribe = createRoute({
    getParentRoute: () => publicLayout,
    path: '/unsubscribe/$token',
    component: lazyRouteComponent(() => import('./pages/unsubscribe-page'), 'UnsubscribePage'),
  });
  return { public: [unsubscribe] as const };
}
