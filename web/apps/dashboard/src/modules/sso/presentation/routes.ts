import { type AnyRoute, createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { z } from 'zod';

const loginSearch = z.object({ email: z.string().max(254).optional().catch(undefined) });

/** What a test sign-in sends back to the settings page (spec 0022 §6.3). */
const settingsSearch = z.object({
  tested: z.literal(1).optional().catch(undefined),
  sso_error: z.string().max(40).optional().catch(undefined),
});

/**
 * Route tree of the sso module (spec 0022). `public` goes under the layout without session:
 * the work-email page and each company's sign-in page. `settings(parent)` goes under the
 * company-guarded layout.
 */
export function createSsoRoutes({ publicLayout }: { publicLayout: AnyRoute }) {
  const login = createRoute({
    getParentRoute: () => publicLayout,
    path: '/login/sso',
    validateSearch: (search: Record<string, unknown>) => loginSearch.parse(search),
    component: lazyRouteComponent(() => import('./pages/sso-login-page'), 'SsoLoginPage'),
  });
  const tenantLogin = createRoute({
    getParentRoute: () => publicLayout,
    path: '/login/sso/$tenantId',
    component: lazyRouteComponent(() => import('./pages/sso-tenant-login-page'), 'SsoTenantLoginPage'),
  });
  const settings = (parent: AnyRoute) =>
    [
      createRoute({
        getParentRoute: () => parent,
        path: '/settings/security/sign-in',
        validateSearch: (search: Record<string, unknown>) => settingsSearch.parse(search),
        component: lazyRouteComponent(() => import('./pages/sign-in-settings-page'), 'SignInSettingsPage'),
      }),
    ] as const;
  return { public: [login, tenantLogin] as const, settings };
}
