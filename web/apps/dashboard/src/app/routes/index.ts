import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { createElement } from 'react';

import { createAiRoutes } from '@/modules/ai';
import { createApiKeysRoutes } from '@/modules/apikeys';
import { createAttributesRoutes } from '@/modules/attributes';
import { createAuditRoutes } from '@/modules/audit';
import { createAutomationsRoutes } from '@/modules/automations';
import { createCallsRoutes } from '@/modules/calls';
import { createCampaignsPublicRoutes, createCampaignsRoutes } from '@/modules/campaigns';
import { createCatalogRoutes } from '@/modules/catalog';
import { createContactsRoutes } from '@/modules/contacts';
import { createConversationsRoutes } from '@/modules/conversations';
import { createCsatRoutes } from '@/modules/csat';
import { createDealsRoutes } from '@/modules/deals';
import { createFlowsRoutes } from '@/modules/flows';
import { createIdentityRoutes } from '@/modules/identity';
import { createInboxesRoutes } from '@/modules/inboxes';
import { createKnowledgeRoutes } from '@/modules/knowledge';
import { createNotificationsRoutes } from '@/modules/notifications';
import { createOnboardingRoutes } from '@/modules/onboarding';
import { createPrivacyRoutes } from '@/modules/privacy';
import { createRemindersRoutes } from '@/modules/reminders';
import { createRepliesRoutes } from '@/modules/replies';
import { createReportsRoutes } from '@/modules/reports';
import { createSearchRoutes } from '@/modules/search';
import { createSlaRoutes } from '@/modules/sla';
import { createSsoRoutes } from '@/modules/sso';
import { createTeamsRoutes } from '@/modules/teams';
import { createTenancyRoutes } from '@/modules/tenancy';

import { CentredLayout, PublicLayout } from '../layout/public-layout';
import { movedRoutes } from './moved-routes';
import { rootRoute } from './root-route';

/**
 * Composes the route trees each module exposes with the layouts of the app: no logic here.
 * Without session: `public`. Behind identity's guard: `centred` (no menu) and `shell`, where the
 * inbox of conversations goes under tenancy's company guard.
 */
const publicLayout = createRoute({
  getParentRoute: () => rootRoute,
  id: 'public',
  component: () => createElement(PublicLayout),
});
const identity = createIdentityRoutes({ root: rootRoute, publicLayout });
const centred = createRoute({ getParentRoute: () => identity.authenticated, id: 'centred', component: CentredLayout });
const shell = createRoute({
  getParentRoute: () => identity.authenticated,
  id: 'shell',
  // Lazy: only who has a session needs the menu (ADR-0023).
  component: lazyRouteComponent(() => import('../layout/app-shell'), 'AppShell'),
});
const tenancy = createTenancyRoutes({ publicLayout, centred, shell });
const sso = createSsoRoutes({ publicLayout });
const csat = createCsatRoutes({ publicLayout });
const campaignsPublic = createCampaignsPublicRoutes({ publicLayout });

export const routeTree = rootRoute.addChildren([
  // Old addresses of the pages that changed section (spec 0087).
  ...movedRoutes,
  publicLayout.addChildren([
    ...identity.public,
    ...tenancy.public,
    ...sso.public,
    ...csat.public,
    ...campaignsPublic.public,
  ]),
  identity.authenticated.addChildren([
    centred.addChildren([...tenancy.centred]),
    shell.addChildren([
      ...identity.account(shell),
      tenancy.tenantLayout.addChildren([
        ...createConversationsRoutes(tenancy.tenantLayout),
        ...tenancy.tenantChildren,
        ...createInboxesRoutes(tenancy.tenantLayout),
        ...createTeamsRoutes(tenancy.tenantLayout),
        ...createRepliesRoutes(tenancy.tenantLayout),
        ...createAutomationsRoutes(tenancy.tenantLayout),
        ...createFlowsRoutes(tenancy.tenantLayout),
        ...createSearchRoutes(tenancy.tenantLayout),
        ...createReportsRoutes(tenancy.tenantLayout),
        ...createSlaRoutes(tenancy.tenantLayout),
        ...createAttributesRoutes(tenancy.tenantLayout),
        ...createAiRoutes(tenancy.tenantLayout),
        ...createKnowledgeRoutes(tenancy.tenantLayout),
        ...createApiKeysRoutes(tenancy.tenantLayout),
        ...createAuditRoutes(tenancy.tenantLayout),
        ...createOnboardingRoutes(tenancy.tenantLayout),
        ...createPrivacyRoutes(tenancy.tenantLayout),
        ...createCampaignsRoutes(tenancy.tenantLayout),
        ...createDealsRoutes(tenancy.tenantLayout),
        ...createCatalogRoutes(tenancy.tenantLayout),
        ...sso.settings(tenancy.tenantLayout),
        ...createContactsRoutes(tenancy.tenantLayout),
        ...createNotificationsRoutes(tenancy.tenantLayout),
        ...createRemindersRoutes(tenancy.tenantLayout),
        ...createCallsRoutes(tenancy.tenantLayout),
      ]),
    ]),
  ]),
]);
